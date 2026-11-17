package approvals_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// clock is a fake clock the tests move by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fixture is a seeded database, a Service on it as auro_registry with a fake
// clock, and a way to open approvals as the Authorizer does.
type fixture struct {
	d          *dbtest.DB
	authorizer *pgxpool.Pool
	clock      *clock
	svc        *approvals.Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	// Real time, to the microsecond Postgres keeps, so the seed's own approval,
	// which expires a day after the seed ran, stays open.
	c := &clock{now: time.Now().UTC().Truncate(time.Microsecond)}
	return &fixture{
		d:          d,
		authorizer: d.PoolAs(t, "auro_authorizer"),
		clock:      c,
		svc:        approvals.NewService(d.PoolAs(t, "auro_registry"), c.Now),
	}
}

// open opens scene 4's approval as auro_authorizer, at the clock's now, with
// expires as its @expires, and commits it.
func (f *fixture) open(t *testing.T, expires time.Duration) uuid.UUID {
	t.Helper()
	r := resource
	o := approvals.Opening{
		ID: uuid.Must(uuid.NewV7()), PendingDecisionID: uuid.Must(uuid.NewV7()), RequestedAt: f.clock.Now(),
		Approvers: "finance-leads", Expires: expires, ActorID: agent, Action: "write",
		ResourceID: &r, RuleID: rule, PolicyID: policy, ApplyID: apply, Reason: reason,
	}
	tx, err := f.authorizer.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := approvals.Open(t.Context(), tx, o); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return o.ID
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) status(t *testing.T, approval uuid.UUID) string {
	t.Helper()
	var s string
	if err := f.d.Pool.QueryRow(t.Context(), `SELECT status FROM approvals.approval WHERE id = $1`, approval).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// card adds a sent teams card of the approval to one approver, as the notifier
// records one.
func (f *fixture) card(t *testing.T, approval, to uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	f.exec(t, `INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, created_at)
		VALUES ($1, $2, $3, 'teams', '{}', $4, $4)`, id, approval, to, f.clock.Now())
	return id
}

func TestApproverFor(t *testing.T) {
	f := newFixture(t)
	id := f.open(t, 24*time.Hour)
	card := f.card(t, id, approver)
	identity := func(t *testing.T, principal uuid.UUID) (issuer, subject string) {
		t.Helper()
		err := f.d.Pool.QueryRow(t.Context(), `SELECT issuer, subject FROM registry.principal_identity WHERE principal_id = $1`, principal).
			Scan(&issuer, &subject)
		if err != nil {
			t.Fatal(err)
		}
		return issuer, subject
	}

	t.Run("Jordan's identity on his card", func(t *testing.T) {
		issuer, subject := identity(t, approver)
		who, approval, err := f.svc.ApproverFor(t.Context(), card, issuer, subject)
		if err != nil || who != approver || approval != id {
			t.Errorf("got %s, %s, %v; want Jordan Blake, %s and no error", who, approval, err, id)
		}
	})

	t.Run("no such card", func(t *testing.T) {
		issuer, subject := identity(t, approver)
		if _, _, err := f.svc.ApproverFor(t.Context(), uuid.Must(uuid.NewV7()), issuer, subject); !errors.Is(err, approvals.ErrNotFound) {
			t.Errorf("got %v, want ErrNotFound", err)
		}
	})

	t.Run("someone else's identity", func(t *testing.T) {
		issuer, subject := identity(t, priya)
		if _, _, err := f.svc.ApproverFor(t.Context(), card, issuer, subject); !errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("got %v, want ErrNotAnApprover", err)
		}
	})

	t.Run("an identity nobody holds", func(t *testing.T) {
		if _, _, err := f.svc.ApproverFor(t.Context(), card, "https://login.northwind.test", "nobody"); !errors.Is(err, approvals.ErrNotAnApprover) {
			t.Errorf("got %v, want ErrNotAnApprover", err)
		}
	})
}

func TestExpire(t *testing.T) {
	f := newFixture(t)
	due := f.open(t, time.Hour)
	open := f.open(t, 24*time.Hour)
	decided := f.open(t, time.Hour)
	f.exec(t, `UPDATE approvals.approval SET status = 'approved', decided_at = $2, decided_by_id = $3 WHERE id = $1`,
		decided, f.clock.Now(), approver)
	f.clock.Add(2 * time.Hour)
	at := f.clock.Now()

	n, err := f.svc.Expire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("Expire changed %d approvals, want 1", n)
	}
	if got := f.count(t, `SELECT count(*) FROM approvals.approval WHERE id = $1 AND status = 'expired' AND updated_at = $2`, due, at); got != 1 {
		t.Errorf("the due approval is %q, want expired with updated_at %s", f.status(t, due), at)
	}
	for name, want := range map[uuid.UUID]string{open: "pending", decided: "approved", seeded: "pending"} {
		if got := f.status(t, name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	if n, err := f.svc.Expire(t.Context()); err != nil || n != 0 {
		t.Errorf("a second Expire changed %d, %v; want 0", n, err)
	}
}
