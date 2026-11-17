//go:build acceptance

package approvalsservice

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/approvals"
)

// Requirement: Open writes an approval and its pool in the caller's transaction.
func TestOpenWritesAnApprovalAndItsPoolInTheCallersTransaction(t *testing.T) {
	e := newEnv(t)
	jordanOnly := []string{e.ids.jordan.String()}

	t.Run("scene 4's approval", func(t *testing.T) {
		at := e.clock.Now()
		o := e.sceneFour(at)
		e.mustOpen(t, o)

		var (
			status                 string
			requestedAt, expiresAt time.Time
			pending, actor, person string
			action, resource       string
			rule, policy, apply    string
			contextJSON            string
			onlyReason             bool
		)
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT status, requested_at, expires_at,
			       coalesce(pending_decision_id::text, ''), actor_id::text, coalesce(on_behalf_of_id::text, ''),
			       action::text, coalesce(resource_id::text, ''),
			       coalesce(rule_id::text, ''), coalesce(policy_id::text, ''), coalesce(apply_id::text, ''),
			       context::text, context = jsonb_build_object('reason', $2::text)
			FROM approvals.approval WHERE id = $1`, o.ID.String(), sceneReason).Scan(
			&status, &requestedAt, &expiresAt,
			&pending, &actor, &person,
			&action, &resource,
			&rule, &policy, &apply,
			&contextJSON, &onlyReason)
		if err != nil {
			t.Fatalf("read the approval Open wrote: %v", err)
		}
		for _, c := range []struct{ what, got, want string }{
			{"status", status, "pending"},
			{"pending_decision_id", pending, o.PendingDecisionID.String()},
			{"actor_id", actor, e.ids.intakeAgent.String()},
			{"on_behalf_of_id", person, ""},
			{"action", action, sceneAction},
			{"resource_id", resource, e.ids.caseSystem.String()},
			{"rule_id", rule, e.ids.rule.String()},
			{"policy_id", policy, e.ids.policy.String()},
			{"apply_id", apply, e.ids.apply.String()},
		} {
			if c.got != c.want {
				t.Errorf("the approval's %s is %q, want %q", c.what, c.got, c.want)
			}
		}
		if !requestedAt.Equal(at) {
			t.Errorf("requested_at is %s, want T, %s", requestedAt, at)
		}
		if want := at.Add(sceneExpires); !expiresAt.Equal(want) {
			t.Errorf("expires_at is %s, want T plus 24 hours, %s", expiresAt, want)
		}
		if !onlyReason {
			t.Errorf("context is %s, want only the reason %q", contextJSON, sceneReason)
		}
		if got := e.approvers(t, o.ID); !slices.Equal(got, jordanOnly) {
			t.Errorf("the pool is %q, want exactly Jordan Blake, %q", got, jordanOnly)
		}
	})

	t.Run("rolled back with its caller", func(t *testing.T) {
		o := e.sceneFour(e.clock.Now())
		if err := e.open(t, o, false); err != nil {
			t.Fatalf("Open: %v", err)
		}
		if n := countRows(t, e.db, `SELECT count(*) FROM approvals.approval WHERE id = $1`, o.ID.String()); n != 0 {
			t.Errorf("%d approvals.approval rows hold its id after the rollback, want none", n)
		}
		if n := countRows(t, e.db, `SELECT count(*) FROM approvals.approver WHERE approval_id = $1`, o.ID.String()); n != 0 {
			t.Errorf("%d approvals.approver rows hold its id after the rollback, want none", n)
		}
	})

	t.Run("the person acted for can't approve their own request", func(t *testing.T) {
		e.joinGroup(t, keyMaya, sceneApprovers)
		if got, want := e.activePeople(t, sceneApprovers), sorted([]string{keyJordan, keyMaya}); !slices.Equal(got, want) {
			t.Fatalf("setup: %s's active people are %q, want %q", sceneApprovers, got, want)
		}

		o := e.sceneFour(e.clock.Now())
		maya := e.ids.maya
		o.ActorID = e.ids.applicantHelper
		o.OnBehalfOfID = &maya
		e.mustOpen(t, o)
		if got := e.approvers(t, o.ID); !slices.Equal(got, jordanOnly) {
			t.Errorf("the pool is %q, want exactly Jordan Blake, %q", got, jordanOnly)
		}
	})

	t.Run("nobody left to decide", func(t *testing.T) {
		// Each Open runs in its own transaction, which is then committed, so an
		// approval Open wrote before giving up would show.
		wantNoApprovers := func(what string, o approvals.Opening) {
			t.Helper()
			if err := e.open(t, o, true); !errors.Is(err, approvals.ErrNoApprovers) {
				t.Errorf("%s: Open returned %v, want ErrNoApprovers", what, err)
			}
			if n := countRows(t, e.db, `SELECT count(*) FROM approvals.approval WHERE id = $1`, o.ID.String()); n != 0 {
				t.Errorf("%s: %d approval rows hold its id, want none", what, n)
			}
		}

		if got := e.activePeople(t, "auditors"); !slices.Equal(got, []string{keyPriya}) {
			t.Fatalf("setup: the seed's auditors group has the active people %q, want Priya Nair alone", got)
		}
		o := e.sceneFour(e.clock.Now())
		priya := e.ids.priya
		o.Approvers = "auditors"
		o.ActorID = e.ids.applicantHelper
		o.OnBehalfOfID = &priya
		wantNoApprovers("auditors, for Priya Nair", o)

		o = e.sceneFour(e.clock.Now())
		o.Approvers = "no-such-group"
		wantNoApprovers("no-such-group", o)

		e.retire(t, e.ids.jordan)
		wantNoApprovers("finance-leads, after Jordan Blake is retired", e.sceneFour(e.clock.Now()))
	})
}
