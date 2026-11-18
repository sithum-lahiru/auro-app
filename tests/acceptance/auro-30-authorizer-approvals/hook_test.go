//go:build acceptance

package authorizerapprovals

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// Requirement: Pending on the hook and Connect opens nothing.
func TestPendingOnTheHookAndConnectOpensNothing(t *testing.T) {
	t.Run("the hook", func(t *testing.T) {
		e := newEnv(t)
		w := decisionlog.NewWriter(e.pool)
		q := decisionlog.NewQueue(w, 1024, newLogger(e.log))
		ctx, cancel := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			_ = q.Run(ctx)
		}()
		// Registered after the pool's, so it runs first: the queue stops before
		// its pool closes.
		t.Cleanup(func() {
			cancel()
			<-stopped
		})
		s := e.build(e.gated(e.writes), w, q, e.log)
		opened := e.approvalCount(t)

		d, err := decide(t, s, e.beyondTheGateway(policy.EntryPointHook))
		if !wantPendingWithNoApproval(t, "the hook request", d, err) {
			return
		}
		// The queue has drained once the row is there.
		if row := e.waitForRow(t, "the hook request", d.ID); row != nil {
			wantPendingRowWithNoApproval(t, "the hook request", row)
		}
		if n := e.approvalCount(t); n != opened {
			t.Errorf("approvals.approval went from %d rows to %d, want no approval opened", opened, n)
		}
	})

	t.Run("Connect", func(t *testing.T) {
		e := newEnv(t)
		s := e.service(e.gated(e.writes))
		opened := e.approvalCount(t)

		d, err := decide(t, s, e.beyondTheGateway(policy.EntryPointConnect))
		if !wantPendingWithNoApproval(t, "the Connect observation", d, err) {
			return
		}
		if row := e.theRow(t, "the Connect observation", d.ID); row != nil {
			wantPendingRowWithNoApproval(t, "the Connect observation", row)
		}
		if n := e.approvalCount(t); n != opened {
			t.Errorf("approvals.approval went from %d rows to %d, want no approval opened", opened, n)
		}
	})
}

// beyondTheGateway is the request the hook or Connect sends for a write to the
// case system, which case-writes-need-approval gates: the Applicant helper, a
// vendor agent, under its seeded identity, for Maya Chen.
func (e *env) beyondTheGateway(way policy.EntryPoint) policy.Request {
	maya := e.maya.as(policy.PrincipalPerson)
	r := policy.Request{
		EntryPoint: way,
		Actor:      e.helper.as(policy.PrincipalVendorAgent),
		OnBehalfOf: &maya,
		Action:     policy.ActionWrite,
		Resource:   &policy.Resource{Type: policy.ResourceSystem, Key: keyCaseSystem},
	}
	switch way {
	case policy.EntryPointHook:
		r.Kind, r.Identification = policy.KindDecision, policy.IdentificationAsserted
	case policy.EntryPointConnect:
		r.Kind, r.Identification = policy.KindObservation, policy.IdentificationObserved
	}
	return r
}

// wantPendingWithNoApproval wants a pending answer that carries no approval id,
// and reports whether the answer was pending at all.
func wantPendingWithNoApproval(t *testing.T, what string, d policy.Decision, err error) bool {
	t.Helper()
	if err != nil {
		t.Errorf("%s: Decide returned an error, want a pending answer: %v", what, err)
		return false
	}
	if d.Result != policy.ResultPending {
		t.Errorf("%s: the answer is %q with reason code %q, want pending", what, d.Result, d.ReasonCode)
		return false
	}
	if d.ApprovalID != uuid.Nil {
		t.Errorf("%s: the pending answer carries approval id %s, want none", what, d.ApprovalID)
	}
	return true
}

func wantPendingRowWithNoApproval(t *testing.T, what string, row map[string]any) {
	t.Helper()
	if row["result"] != "pending" {
		t.Errorf("%s: the row's result is %v, want pending", what, row["result"])
	}
	if row["approval_id"] != nil {
		t.Errorf("%s: the row's approval_id is %v, want null", what, row["approval_id"])
	}
}
