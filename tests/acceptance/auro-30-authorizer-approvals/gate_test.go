//go:build acceptance

package authorizerapprovals

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// Requirement: A gateway gate opens its approval with its pending row.
func TestAGatewayGateOpensItsApprovalWithItsPendingRow(t *testing.T) {
	t.Run("scene 4 waits", func(t *testing.T) {
		e := newEnv(t)
		s := e.service(e.gated(e.updates))

		d, err := decide(t, s, e.scene4())
		approval := e.wantPending(t, "scene 4's request", d, err)
		if approval == uuid.Nil {
			return
		}
		row := e.theRow(t, "scene 4's request", d.ID)
		if row == nil {
			return
		}
		for _, want := range []struct {
			column, what string
			id           uuid.UUID
		}{
			{"actor_id", "the principal keyed " + keyApplicantHelper, e.ids.helper},
			{"on_behalf_of_id", "the principal keyed " + keyMaya, e.ids.maya},
			{"resource_id", "the resource keyed " + keyUpdateCase, e.ids.updateCase},
		} {
			if !sameID(row[want.column], want.id) {
				t.Errorf("the row's %s is %v, want %s, %s", want.column, row[want.column], want.what, want.id)
			}
		}

		a, ok := e.approvalRow(t, approval)
		if !ok {
			t.Fatalf("approvals.approval holds no row with the answer's approval id %s", approval)
		}
		if a.status != "pending" {
			t.Errorf("the approval's status is %s, want pending", a.status)
		}
		if !strings.EqualFold(a.pendingDecision, d.ID.String()) {
			t.Errorf("the approval's pending_decision_id is %q, want the row's id, %s", a.pendingDecision, d.ID)
		}
		for _, c := range []struct{ column, got string }{
			{"actor_id", a.actor},
			{"on_behalf_of_id", a.person},
			{"action", a.action},
			{"resource_id", a.resource},
		} {
			want, _ := row[c.column].(string) // a null is ""
			if !strings.EqualFold(c.got, want) {
				t.Errorf("the approval's %s is %q, want the row's, %q", c.column, c.got, want)
			}
		}
		if want := e.at.Add(gateExpires); !a.expiresAt.Equal(want) {
			t.Errorf("the approval's expires_at is %s, want T plus 24 hours, %s", a.expiresAt, want)
		}
		if got, want := e.approversOf(t, approval), []string{e.ids.jordan.String()}; !slices.Equal(got, want) {
			t.Errorf("the approval's pool is %q, want exactly Jordan Blake, %q", got, want)
		}
	})

	t.Run("Open rolls back with its row", func(t *testing.T) {
		e := newEnv(t)
		maya, resource, rule, pack := e.ids.maya, e.ids.updateCase, e.ids.updatesRule, e.ids.updatesPolicy
		ids := decisionlog.Resolved{
			Actor:         e.ids.helper,
			OnBehalfOf:    &maya,
			Resource:      &resource,
			WinningRule:   &rule,
			WinningPolicy: &pack,
		}
		winning := policy.Match{Rule: e.updates.rule, Policy: e.updates.policy, Effect: policy.EffectRequireApproval}
		o := authorizer.Opening{
			ID:     newID(),
			At:     e.at,
			Action: policy.ActionCall,
			Decision: policy.Decision{
				ID:         newID(),
				Result:     policy.ResultPending,
				Reason:     "Waiting for approval under " + e.updates.rule + ": a Finance lead approves this.",
				ReasonCode: policy.ReasonApprovalRequired,
				Winning:    winning,
				Matched:    []policy.Match{winning},
				ApplyID:    e.ids.apply,
			},
			Approvers: e.updates.approvers,
			Expires:   e.updates.expires,
		}

		ctx := t.Context()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin a transaction as %s: %v", roleAuthorizer, err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if err := approvals.NewRetries(e.pool).Open(ctx, tx, ids, o); err != nil {
			t.Fatalf("Retries.Open with scene 4's opening: %v", err)
		}
		// Not a scenario's step: Open wrote the approval, so the rollback has
		// something to undo.
		var inside int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM approvals.approval WHERE id = $1::uuid`, o.ID.String()).Scan(&inside); err != nil {
			t.Fatalf("read the approval inside Open's transaction: %v", err)
		}
		if inside != 1 {
			t.Fatalf("inside its transaction, %d approvals.approval rows hold the opening's id, want the one Open wrote", inside)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatalf("roll back Open's transaction: %v", err)
		}

		if n := countRows(t, e.db, `SELECT count(*) FROM approvals.approval WHERE id = $1::uuid`, o.ID.String()); n != 0 {
			t.Errorf("%d approvals.approval rows hold the opening's id after the rollback, want none", n)
		}
	})

	t.Run("nobody left to decide", func(t *testing.T) {
		e := newEnv(t)
		g := e.updates
		g.approvers = "no-such-group"
		s := e.service(e.gated(g))
		decisions, opened := e.decisionCount(t), e.approvalCount(t)

		d, err := decide(t, s, e.scene4())
		if err == nil {
			t.Errorf("Decide returned no error, want one beside its unavailable deny")
		}
		if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonUnavailable {
			t.Errorf("the answer is %q with reason code %q, want a deny with %s", d.Result, d.ReasonCode, policy.ReasonUnavailable)
		}
		causes := []any{}
		for _, entry := range e.log.events("authorizer.unavailable") {
			causes = append(causes, entry["cause"])
		}
		if !slices.Contains(causes, any("no_approvers")) {
			t.Errorf("authorizer.unavailable names the causes %v, want no_approvers", causes)
		}
		if n := e.decisionCount(t); n != decisions {
			t.Errorf("decisions.decision went from %d rows to %d, want no row written", decisions, n)
		}
		if n := e.approvalCount(t); n != opened {
			t.Errorf("approvals.approval went from %d rows to %d, want no approval written", opened, n)
		}
	})
}
