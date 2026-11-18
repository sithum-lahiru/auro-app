//go:build acceptance

package mcproute

import (
	"testing"
)

// Requirement: Nothing Auro holds reaches the case system.
func TestNothingAuroHoldsReachesTheCaseSystem(t *testing.T) {
	t.Run("an allowed call", func(t *testing.T) {
		s := endToEnd(t)
		mark := s.caseSystemMark(t)

		resp := s.callTool(t, s.intakeAgentToken(), "search_cases", searchArguments, nil)
		var calls []stubRequest
		for _, r := range s.caseSystemSince(t, mark) {
			if r.RPC == "tools/call" {
				calls = append(calls, r)
			}
		}
		if len(calls) != 1 || calls[0].Tool != "search_cases" {
			t.Fatalf("the stub case system received tools/call for %q, want search_cases once. The gateway answered %s",
				toolCalls(calls), resp.show())
		}
		if _, sent := calls[0].Header["authorization"]; sent {
			t.Error("the stub case system received the call with an authorization header")
		}
	})

	t.Run("a token on other methods", func(t *testing.T) {
		s := endToEnd(t)
		token := s.intakeAgentToken()
		mark := s.caseSystemMark(t)

		s.mcp(t, s.mcpBase, token, "initialize", initializeParams(), withApprovalToken())
		s.listTools(t, token, withApprovalToken())
		s.mcp(t, s.mcpBase, token, "ping", nil, withApprovalToken())

		got := s.caseSystemSince(t, mark)
		if len(got) == 0 {
			t.Fatal("the stub case system received no request at all, so its never seeing the header would prove nothing")
		}
		for _, r := range got {
			if _, sent := r.Header["x-auro-approval-token"]; sent {
				t.Errorf("the stub case system received %s with an x-auro-approval-token header", describe([]stubRequest{r}))
			}
		}
	})
}
