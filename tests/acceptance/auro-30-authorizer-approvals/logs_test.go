//go:build acceptance

package authorizerapprovals

import (
	"strings"
	"testing"
)

// Requirement: The Authorizer's logs carry no content. Its other scenario,
// "after decisions and refusals", runs the binary, in ./binary.
func TestTheAuthorizersLogsCarryNoContent(t *testing.T) {
	t.Run("a token that names no approval, at the gateway", func(t *testing.T) {
		const canary = "apt-canary-3f9a"
		e := newEnv(t)
		s := e.service(e.gated(e.updates))

		r := e.scene4()
		r.ApprovalToken = canary
		d, err := decide(t, s, r)
		e.wantInvalid(t, "scene 4's request with the canary as its token", d, err)

		// Not a scenario's step: the buffer is where the Service logs, so a line
		// missing from it shows nothing.
		decided := false
		for _, entry := range e.log.events("authorizer.decided") {
			if id, _ := entry["decision_id"].(string); strings.EqualFold(id, d.ID.String()) {
				decided = true
			}
		}
		if !decided {
			t.Errorf("the buffer holds no authorizer.decided line for decision %s, so it can't show what the Service logged", d.ID)
		}
		if strings.Contains(e.log.String(), canary) {
			t.Errorf("a line in the buffer holds the token as it was sent")
		}
		if row := queryString(t, e.db, `SELECT to_jsonb(d)::text FROM decisions.decision d WHERE d.id = $1::uuid`, d.ID.String()); strings.Contains(row, canary) {
			t.Errorf("a column of the decision's row holds the token as it was sent")
		}
	})
}
