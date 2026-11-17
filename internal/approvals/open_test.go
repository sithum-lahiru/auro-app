package approvals_test

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The rest of scene 4 from the seed: its apply, the two other people, the
// Applicant helper, which acts for a person, and Microsoft 365 Copilot, a second
// agent that isn't the actor.
var (
	apply           = uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")
	maya            = uuid.MustParse("5eed0100-0000-4000-8000-000000000001")
	priya           = uuid.MustParse("5eed0100-0000-4000-8000-000000000003")
	applicantHelper = uuid.MustParse("5eed0100-0000-4000-8000-000000000005")
	copilot         = uuid.MustParse("5eed0100-0000-4000-8000-000000000006")
)

const reason = "Writes to the case system need a Finance lead's approval."

func TestOpen(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	authorizer := d.PoolAs(t, "auro_authorizer")
	at := time.Date(2026, 11, 16, 9, 30, 0, 0, time.UTC)

	scene := func() approvals.Opening {
		r := resource
		return approvals.Opening{
			ID:                uuid.Must(uuid.NewV7()),
			PendingDecisionID: uuid.Must(uuid.NewV7()),
			RequestedAt:       at,
			Approvers:         "finance-leads",
			Expires:           24 * time.Hour,
			ActorID:           agent,
			Action:            "write",
			ResourceID:        &r,
			RuleID:            rule,
			PolicyID:          policy,
			ApplyID:           apply,
			Reason:            reason,
		}
	}
	// open runs Open as auro_authorizer in a transaction the test owns, which it
	// then commits or rolls back. It commits after an error too, so a test can
	// see that Open wrote nothing and left the transaction usable.
	open := func(t *testing.T, o approvals.Opening, commit bool) error {
		t.Helper()
		tx, err := authorizer.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		openErr := approvals.Open(t.Context(), tx, o)
		if !commit {
			if err := tx.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
			return openErr
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatalf("the caller's transaction can't commit after Open returned %v: %v", openErr, err)
		}
		return openErr
	}
	pool := func(t *testing.T, approval uuid.UUID) []uuid.UUID {
		t.Helper()
		rows, err := d.Pool.Query(t.Context(), `SELECT principal_id FROM approvals.approver WHERE approval_id = $1 ORDER BY principal_id`, approval)
		if err != nil {
			t.Fatal(err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	approvalRows := func(t *testing.T, id uuid.UUID) int {
		t.Helper()
		var n int
		if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM approvals.approval WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// join adds a membership until the subtest ends.
	join := func(t *testing.T, person uuid.UUID, group, source, issuer string) {
		t.Helper()
		exec(t, `INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
			SELECT id, $2, $3::vocab.object_source, $4, now() FROM registry."group" WHERE key = $1`, group, person, source, issuer)
		t.Cleanup(func() {
			_, _ = d.Pool.Exec(context.Background(), `DELETE FROM registry.group_member m USING registry."group" g
				WHERE m.group_id = g.id AND g.key = $1 AND m.principal_id = $2 AND m.source = $3::vocab.object_source AND m.issuer = $4`,
				group, person, source, issuer)
		})
	}
	jordanOnly := []uuid.UUID{approver}

	t.Run("scene 4's approval", func(t *testing.T) {
		o := scene()
		if err := open(t, o, true); err != nil {
			t.Fatal(err)
		}
		var (
			status                         string
			requestedAt, expiresAt         time.Time
			pending, onBehalfOf            *uuid.UUID
			actor                          uuid.UUID
			action                         string
			res, ruleID, policyID, applyID *uuid.UUID
			onlyReason                     bool
		)
		err := d.Pool.QueryRow(t.Context(), `
			SELECT status, requested_at, expires_at, pending_decision_id, actor_id, on_behalf_of_id, action::text,
			       resource_id, rule_id, policy_id, apply_id, context = jsonb_build_object('reason', $2::text)
			FROM approvals.approval WHERE id = $1`, o.ID, reason).Scan(
			&status, &requestedAt, &expiresAt, &pending, &actor, &onBehalfOf, &action,
			&res, &ruleID, &policyID, &applyID, &onlyReason)
		if err != nil {
			t.Fatal(err)
		}
		if status != "pending" || action != "write" || actor != agent || onBehalfOf != nil {
			t.Errorf("status %q, action %q, actor %s, on behalf of %v; want pending, write, the intake agent and nobody", status, action, actor, onBehalfOf)
		}
		if pending == nil || *pending != o.PendingDecisionID {
			t.Errorf("pending_decision_id is %v, want %s", pending, o.PendingDecisionID)
		}
		for name, got := range map[string]*uuid.UUID{"resource_id": res, "rule_id": ruleID, "policy_id": policyID, "apply_id": applyID} {
			want := map[string]uuid.UUID{"resource_id": resource, "rule_id": rule, "policy_id": policy, "apply_id": apply}[name]
			if got == nil || *got != want {
				t.Errorf("%s is %v, want %s", name, got, want)
			}
		}
		if !requestedAt.Equal(at) || !expiresAt.Equal(at.Add(24*time.Hour)) {
			t.Errorf("requested_at %s and expires_at %s, want %s and 24 hours later", requestedAt, expiresAt, at)
		}
		if !onlyReason {
			t.Error("context holds more or less than the reason")
		}
		if got := pool(t, o.ID); !slices.Equal(got, jordanOnly) {
			t.Errorf("the pool is %s, want exactly Jordan Blake", got)
		}
	})

	t.Run("rolled back with its caller", func(t *testing.T) {
		o := scene()
		if err := open(t, o, false); err != nil {
			t.Fatal(err)
		}
		if n := approvalRows(t, o.ID); n != 0 || len(pool(t, o.ID)) != 0 {
			t.Errorf("%d approval rows and pool %s after the rollback, want none", n, pool(t, o.ID))
		}
	})

	t.Run("the person acted for can't approve their own request", func(t *testing.T) {
		join(t, maya, "finance-leads", "declared", "")
		o := scene()
		m := maya
		o.ActorID, o.OnBehalfOfID = applicantHelper, &m
		if err := open(t, o, true); err != nil {
			t.Fatal(err)
		}
		if got := pool(t, o.ID); !slices.Equal(got, jordanOnly) {
			t.Errorf("the pool is %s, want exactly Jordan Blake", got)
		}
	})

	t.Run("a person acting for themselves can't approve", func(t *testing.T) {
		join(t, maya, "finance-leads", "declared", "")
		o := scene()
		o.ActorID = approver
		if err := open(t, o, true); err != nil {
			t.Fatal(err)
		}
		if got := pool(t, o.ID); !slices.Equal(got, []uuid.UUID{maya}) {
			t.Errorf("the pool is %s, want exactly Maya Chen", got)
		}
	})

	t.Run("a member through two sources is asked once", func(t *testing.T) {
		join(t, approver, "finance-leads", "observed", "https://login.northwind.test")
		o := scene()
		if err := open(t, o, true); err != nil {
			t.Fatal(err)
		}
		if got := pool(t, o.ID); !slices.Equal(got, jordanOnly) {
			t.Errorf("the pool is %s, want Jordan Blake once", got)
		}
	})

	t.Run("an agent member is left out of the pool", func(t *testing.T) {
		join(t, applicantHelper, "finance-leads", "declared", "")
		o := scene()
		if err := open(t, o, true); err != nil {
			t.Fatal(err)
		}
		if got := pool(t, o.ID); !slices.Equal(got, jordanOnly) {
			t.Errorf("the pool is %s, want exactly Jordan Blake", got)
		}
	})

	t.Run("an agent alone doesn't keep the pool non-empty", func(t *testing.T) {
		join(t, copilot, "finance-leads", "declared", "")
		exec(t, `UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE id = $1`, approver)
		t.Cleanup(func() {
			_, _ = d.Pool.Exec(context.Background(), `UPDATE registry.principal SET status = 'active', retired_at = NULL WHERE id = $1`, approver)
		})
		o := scene()
		if err := open(t, o, true); !errors.Is(err, approvals.ErrNoApprovers) {
			t.Errorf("Open returned %v with the pool %s, want ErrNoApprovers", err, pool(t, o.ID))
		}
		if n := approvalRows(t, o.ID); n != 0 {
			t.Errorf("%d approval rows hold its id, want none", n)
		}
	})

	t.Run("nobody left to decide", func(t *testing.T) {
		wantNoApprovers := func(t *testing.T, o approvals.Opening) {
			t.Helper()
			if err := open(t, o, true); !errors.Is(err, approvals.ErrNoApprovers) {
				t.Errorf("Open returned %v, want ErrNoApprovers", err)
			}
			if n := approvalRows(t, o.ID); n != 0 {
				t.Errorf("%d approval rows hold its id, want none", n)
			}
		}
		t.Run("auditors, for Priya Nair, its only member", func(t *testing.T) {
			o := scene()
			p := priya
			o.Approvers, o.ActorID, o.OnBehalfOfID = "auditors", applicantHelper, &p
			wantNoApprovers(t, o)
		})
		t.Run("a group that doesn't exist", func(t *testing.T) {
			o := scene()
			o.Approvers = "no-such-group"
			wantNoApprovers(t, o)
		})
		t.Run("Jordan Blake retired", func(t *testing.T) {
			exec(t, `UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE id = $1`, approver)
			t.Cleanup(func() {
				_, _ = d.Pool.Exec(context.Background(), `UPDATE registry.principal SET status = 'active', retired_at = NULL WHERE id = $1`, approver)
			})
			wantNoApprovers(t, scene())
		})
		t.Run("the group retired", func(t *testing.T) {
			exec(t, `UPDATE registry."group" SET status = 'retired', retired_at = now() WHERE key = 'finance-leads'`)
			t.Cleanup(func() {
				_, _ = d.Pool.Exec(context.Background(), `UPDATE registry."group" SET status = 'active', retired_at = NULL WHERE key = 'finance-leads'`)
			})
			wantNoApprovers(t, scene())
		})
	})

	t.Run("an expiry that isn't after the request", func(t *testing.T) {
		o := scene()
		o.Expires = 0
		if err := open(t, o, true); err == nil || errors.Is(err, approvals.ErrNoApprovers) {
			t.Errorf("Open returned %v, want an error that isn't ErrNoApprovers", err)
		}
		if n := approvalRows(t, o.ID); n != 0 {
			t.Errorf("%d approval rows hold its id, want none", n)
		}
	})

	// The data-model delta: the Authorizer can open an approval, which the
	// subtests above do as auro_authorizer, and can change nothing after that.
	t.Run("auro_authorizer can't change an approval it opened", func(t *testing.T) {
		o := scene()
		if err := open(t, o, true); err != nil {
			t.Fatal(err)
		}
		for name, sql := range map[string]string{
			"update its status":     `UPDATE approvals.approval SET status = 'approved' WHERE id = $1`,
			"delete it":             `DELETE FROM approvals.approval WHERE id = $1`,
			"delete its pool":       `DELETE FROM approvals.approver WHERE approval_id = $1`,
			"insert a notification": `INSERT INTO approvals.notification (id, approval_id, approver_id, channel, created_at) VALUES (gen_random_uuid(), $1, '5eed0100-0000-4000-8000-000000000002', 'teams', now())`,
		} {
			err := d.AsRole(t, "auro_authorizer", func(tx pgx.Tx) error {
				_, err := tx.Exec(t.Context(), sql, o.ID)
				return err
			})
			if err == nil || !strings.Contains(err.Error(), "permission denied") {
				t.Errorf("%s: %v, want permission denied", name, err)
			}
		}
	})
}

func TestTokenHash(t *testing.T) {
	// sha256 of "5eed0c00-0000-4000-8000-000000000001", from shasum -a 256.
	const want = "66158230d89fee0f847becff1529a87b7da905d6636320b8c9fcf82b6fdc4cfe"
	for _, text := range []string{"5eed0c00-0000-4000-8000-000000000001", "5EED0C00-0000-4000-8000-000000000001"} {
		if got := hex.EncodeToString(approvals.TokenHash(uuid.MustParse(text))); got != want {
			t.Errorf("TokenHash(%s) is %s, want the hash of the lower-case text, %s", text, got, want)
		}
	}
	if approvals.RetryWindow != 15*time.Minute {
		t.Errorf("RetryWindow is %s, want 15 minutes (ADR-032)", approvals.RetryWindow)
	}
}
