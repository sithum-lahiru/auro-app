//go:build acceptance

package authorizerapprovals

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

// Requirement: A retry with no header uses the one approval that fits.
func TestARetryWithNoHeaderUsesTheOneApprovalThatFits(t *testing.T) {
	t.Run("exactly one fits", func(t *testing.T) {
		e := newEnv(t)
		approval := e.approved(t, e.scene4Binding())
		s := e.service(e.gated(e.updates))
		opened := e.approvalCount(t)

		d, err := decide(t, s, e.scene4())
		if e.wantAllow(t, "scene 4's request with no token", d, err, approval) {
			e.wantUsedBy(t, "scene 4's request with no token", approval, d.ID)
		}
		if n := e.approvalCount(t); n != opened {
			t.Errorf("approvals.approval went from %d rows to %d, want no new approval opened", opened, n)
		}
	})

	t.Run("none fits", func(t *testing.T) {
		e := newEnv(t)
		jordan := e.ids.jordan
		other := e.approved(t, e.scene4Binding().forPerson(&jordan))
		s := e.service(e.gated(e.updates))
		before := e.approvalIDs(t)

		d, err := decide(t, s, e.scene4())
		if approval := e.wantPending(t, "scene 4's request with no token", d, err); approval != uuid.Nil {
			e.wantNewApproval(t, "scene 4's request with no token", approval, before)
		}
		e.wantUnused(t, "the approval for Jordan Blake", other)
	})

	t.Run("a person nobody has seen", func(t *testing.T) {
		e := newEnv(t)
		other := e.approved(t, e.scene4Binding().forPerson(nil))
		s := e.service(e.gated(e.updates))
		before := e.approvalIDs(t)

		r := e.scene4()
		p := unseen()
		r.OnBehalfOf = &p
		d, err := decide(t, s, r)
		if approval := e.wantPending(t, "scene 4's request for someone nobody has seen", d, err); approval != uuid.Nil {
			e.wantNewApproval(t, "scene 4's request for someone nobody has seen", approval, before)
		}
		e.wantUnused(t, "the approval for the Applicant helper with no person", other)
		wantNotLogged(t, e.log, "authorizer.approval_raced")
	})

	t.Run("two fit", func(t *testing.T) {
		e := newEnv(t)
		first := e.approved(t, e.scene4Binding())
		second := e.approved(t, e.scene4Binding())
		s := e.service(e.gated(e.updates))
		before := e.approvalIDs(t)

		d, err := decide(t, s, e.scene4())
		// before holds both approved approvals, so a new one is a third.
		if approval := e.wantPending(t, "scene 4's request with no token", d, err); approval != uuid.Nil {
			e.wantNewApproval(t, "scene 4's request with no token", approval, before)
		}
		e.wantUnused(t, "the first approved approval", first)
		e.wantUnused(t, "the second approved approval", second)

		fits := []any{}
		for _, entry := range e.log.events("authorizer.approval_ambiguous") {
			fits = append(fits, entry["fits"])
		}
		// A JSON number decodes as a float64.
		if !slices.Contains(fits, any(float64(2))) {
			t.Errorf("authorizer.approval_ambiguous names fits %v, want a line with fits 2", fits)
		}
	})
}
