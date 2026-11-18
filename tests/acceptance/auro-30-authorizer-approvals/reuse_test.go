//go:build acceptance

package authorizerapprovals

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Requirement: A call held again reuses the approval still waiting.
func TestACallHeldAgainReusesTheApprovalStillWaiting(t *testing.T) {
	t.Run("asked again before anyone answers", func(t *testing.T) {
		e := newEnv(t)
		s := e.service(e.gated(e.updates))

		first, err := decide(t, s, e.scene4())
		opened := e.wantPending(t, "the first call", first, err)
		second, err := decide(t, s, e.scene4())
		reused := e.wantPending(t, "the second call", second, err)
		if opened == uuid.Nil || reused == uuid.Nil {
			return
		}
		// wantPending has checked each row carries its own answer's approval id.
		if reused != opened {
			t.Errorf("the second call is pending with approval %s, want the first's, %s", reused, opened)
		}
		if n := e.bindingCount(t, e.scene4Binding()); n != 1 {
			t.Errorf("%d approvals bind scene 4's request, want exactly one", n)
		}

		lines := e.log.events("authorizer.approval_reused")
		if len(lines) != 1 {
			t.Fatalf("authorizer.approval_reused was logged %d times, want once: %v", len(lines), lines)
		}
		if got, _ := lines[0]["decision_id"].(string); !strings.EqualFold(got, second.ID.String()) {
			t.Errorf("authorizer.approval_reused names decision_id %v, want the second row's, %s", lines[0]["decision_id"], second.ID)
		}
	})

	t.Run("a waiting approval that has expired", func(t *testing.T) {
		e := newEnv(t)
		e.waiting(t, e.scene4Binding(), e.at.Add(-time.Second))
		s := e.service(e.gated(e.updates))
		before := e.approvalIDs(t)

		d, err := decide(t, s, e.scene4())
		if approval := e.wantPending(t, "scene 4's request with no token", d, err); approval != uuid.Nil {
			e.wantNewApproval(t, "scene 4's request with no token", approval, before)
		}
	})

	t.Run("a waiting approval for someone else", func(t *testing.T) {
		e := newEnv(t)
		jordan := e.ids.jordan
		e.waiting(t, e.scene4Binding().forPerson(&jordan), e.at.Add(gateExpires))
		s := e.service(e.gated(e.updates))
		before := e.approvalIDs(t)

		d, err := decide(t, s, e.scene4())
		if approval := e.wantPending(t, "scene 4's request with no token", d, err); approval != uuid.Nil {
			e.wantNewApproval(t, "scene 4's request with no token", approval, before)
		}
	})
}
