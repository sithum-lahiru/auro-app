package approvals

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals/internal/queries"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// counter counts the statements a pool runs.
type counter struct{ n atomic.Int32 }

func (c *counter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c *counter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// A page of 200 is one query, and each row's CanDecide is IsApprover's answer
// for it (AURO-238, decision 3).
func TestAPageOf200IsOneQuery(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	var (
		jordan = uuid.MustParse("5eed0100-0000-4000-8000-000000000002")
		agent  = uuid.MustParse("5eed0100-0000-4000-8000-000000000004")
		rule   = uuid.MustParse("5eed0700-0000-4000-8000-000000000005")
		policy = uuid.MustParse("5eed0800-0000-4000-8000-000000000003")
		apply  = uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")
	)
	// Maya joins Jordan in finance-leads, so an approval Jordan asks for still
	// has someone to decide it.
	if _, err := d.Pool.Exec(t.Context(), `
		INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
		SELECT g.id, p.id, 'declared'::vocab.object_source, '', now()
		FROM registry."group" g, registry.principal p
		WHERE g.key = 'finance-leads' AND p.key = 'maya.chen'`); err != nil {
		t.Fatal(err)
	}
	// Newer than the seed's scene 4, so the page is these 200. Jordan is the
	// actor of every other one, so he's left out of its pool.
	at := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	authorizer := d.PoolAs(t, "auro_authorizer")
	for i := range 200 {
		actor := agent
		if i%2 == 0 {
			actor = jordan
		}
		tx, err := authorizer.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		err = Open(t.Context(), tx, Opening{
			ID: uuid.Must(uuid.NewV7()), PendingDecisionID: uuid.Must(uuid.NewV7()), RequestedAt: at.Add(time.Duration(i) * time.Second),
			Approvers: "finance-leads", Expires: 24 * time.Hour, ActorID: actor, Action: "write",
			RuleID: rule, PolicyID: policy, ApplyID: apply, Reason: "A page of 200.",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	cfg := d.PoolAs(t, "auro_registry").Config()
	c := &counter{}
	cfg.ConnConfig.Tracer = c
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.n.Store(0)

	list, _, err := NewReader(pool).List(t.Context(), Viewer{PrincipalID: jordan, At: time.Now()}, []string{"pending"}, nil, 200)
	if err != nil {
		t.Fatal(err)
	}
	if n := c.n.Load(); n != 1 {
		t.Errorf("the page ran %d queries, want 1", n)
	}
	if len(list) != 200 {
		t.Fatalf("the page has %d approvals, want 200", len(list))
	}
	q := queries.New(d.Pool)
	var can int
	for _, a := range list {
		want, err := q.IsApprover(t.Context(), queries.IsApproverParams{ApprovalID: a.ID, PrincipalID: jordan})
		if err != nil {
			t.Fatal(err)
		}
		if a.CanDecide != want {
			t.Errorf("approval %s has CanDecide %t, and IsApprover says %t", a.ID, a.CanDecide, want)
		}
		if a.CanDecide {
			can++
		}
	}
	if can != 100 {
		t.Errorf("Jordan can decide %d of the 200, want the 100 he didn't ask for", can)
	}
}
