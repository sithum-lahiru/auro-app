//go:build acceptance

package mcproute

import (
	"slices"
	"testing"
)

// Requirement: An agent's tool list is the Authorizer's.
func TestAnAgentsToolListIsTheAuthorizers(t *testing.T) {
	t.Run("the intake agent", func(t *testing.T) {
		s := endToEnd(t)
		rowMark := s.decisionMark(t)

		resp := s.listTools(t, s.intakeAgentToken(), nil)
		want := []string{"search_cases", "update_case", "send_case_file"}
		if got := resp.toolNames(); !slices.Equal(got, want) {
			t.Errorf("the intake agent's tools are %q, want exactly %q. %s", got, want, resp.show())
		}
		if rows := s.decisionsSince(t, rowMark, 0); len(rows) > 0 {
			t.Errorf("tools/list wrote %d decision rows, want none: %v", len(rows), rows)
		}
	})

	t.Run("an agent the registry doesn't know", func(t *testing.T) {
		s := endToEnd(t)
		resp := s.listTools(t, s.unknownAgentToken(), nil)
		switch {
		case resp.message == nil || resp.message["error"] != nil || resp.message["result"] == nil:
			t.Errorf("an unknown agent's tools/list got no result, %s", resp.show())
		case len(resp.toolNames()) > 0:
			t.Errorf("an unknown agent's result holds %q, want no tools", resp.toolNames())
		}
	})
}
