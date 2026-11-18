//go:build acceptance

package authorizerbinary

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

// Requirement: The Authorizer's logs carry no content. The scenario runs its own
// Authorizer, because it ends by stopping it, and so its output holds only what
// the scenario did. The requirement's other scenario, "a token that names no
// approval, at the gateway", runs a Service, in the parent directory.
func TestTheAuthorizersLogsCarryNoContent(t *testing.T) {
	t.Run("after decisions and refusals", func(t *testing.T) {
		e := newSeededEnv(t)
		a := e.start(t)

		_, err := a.decide(t, scene2(t))
		wantCode(t, err, codes.OK)

		// Sent again with a token. The call only has to come back: how it is
		// answered is "a request the contract refuses".
		withToken := scene2(t)
		withToken.ApprovalToken = approvalToken
		_, _ = a.decide(t, withToken)

		// Stopped as a deployment stops it. 30 s is what AURO-18's design.md gives
		// the container, and the scenario names no time of its own.
		if _, exited := a.terminate(t, 30*time.Second); !exited {
			t.Fatalf("the Authorizer was still running 30 s after SIGTERM:\n%s", a.tail())
		}

		out := a.output()
		for _, value := range []string{
			scene2ActorSubject,
			scene2PersonSubject,
			scene2Correlation,
			scene2Domain,
			approvalToken,
		} {
			if strings.Contains(out, value) {
				t.Errorf("the Authorizer's stdout or stderr contains %s", value)
			}
		}
	})
}
