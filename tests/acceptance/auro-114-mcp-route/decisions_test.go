//go:build acceptance

package mcproute

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Requirement: Tool lists and calls are decided by the Authorizer, and fail closed.
func TestToolListsAndCallsAreDecidedByTheAuthorizerAndFailClosed(t *testing.T) {
	t.Run("the processor", func(t *testing.T) {
		for _, file := range configFiles {
			p := processor(t, file, parseYAML(t, file))
			if p == nil {
				continue
			}
			for _, field := range [][2]string{
				{"kind", "remote"},
				{"host", "authorizer:9090"},
				{"failureMode", "failClosed"},
			} {
				if got := text(p[field[0]]); got != field[1] {
					t.Errorf("%s's processor has %s %q, want %q", file, field[0], got, field[1])
				}
			}
			if got := text(dig(p, "policies", "http", "requestTimeout")); got != "500ms" {
				t.Errorf("%s's processor has policies.http.requestTimeout %q, want 500ms", file, got)
			}
			want := map[string]any{"tools/list": "response", "tools/call": "request"}
			if !reflect.DeepEqual(p["methods"], want) {
				t.Errorf("%s's processor has methods %v, want exactly tools/list: response and tools/call: request", file, p["methods"])
			}
		}
	})

	t.Run("a forbidden call", func(t *testing.T) {
		s := endToEnd(t)
		mark := s.caseSystemMark(t)

		resp := s.callTool(t, s.intakeAgentToken(), "send_case_file", sendArguments, nil)
		if !resp.isError() {
			t.Errorf("send_case_file's result isn't an error, %s", resp.show())
		}
		if !strings.Contains(resp.words(), "case-files-stay-in-the-agency") {
			t.Errorf("send_case_file's result doesn't name case-files-stay-in-the-agency, %s", resp.show())
		}
		if calls := toolCalls(s.caseSystemSince(t, mark)); len(calls) > 0 {
			t.Errorf("the stub case system received tools/call for %q, want none", calls)
		}
	})

	t.Run("the Authorizer is stopped", func(t *testing.T) {
		s := freshStack(t)
		s.wantToolsBefore(t, "stopping the Authorizer")
		mustDocker(t, "stop", "--time", "5", s.authorizer)
		s.wantFailedClosed(t)
	})

	t.Run("the Authorizer hangs", func(t *testing.T) {
		s := freshStack(t)
		s.wantToolsBefore(t, "pausing the Authorizer")
		mustDocker(t, "pause", s.authorizer)
		t.Cleanup(func() { detached("unpause", s.authorizer) })
		s.wantFailedClosed(t)
	})
}

// processor is the one entry of a config file's mcp.policies.mcpGuardrails.processors,
// or nil, after an error, when there isn't exactly one.
func processor(t *testing.T, file string, doc map[string]any) map[string]any {
	t.Helper()
	processors := list(dig(doc, "mcp", "policies", "mcpGuardrails", "processors"))
	if len(processors) != 1 {
		t.Errorf("%s's mcp.policies.mcpGuardrails.processors holds %d entries, want one", file, len(processors))
		return nil
	}
	p, ok := processors[0].(map[string]any)
	if !ok {
		t.Errorf("%s's processor isn't a mapping: %v", file, processors[0])
		return nil
	}
	return p
}

// wantToolsBefore stops the test unless the intake agent's list holds tools, so a
// refusal once the Authorizer is taken away is down to its absence.
func (s *stack) wantToolsBefore(t *testing.T, what string) {
	t.Helper()
	resp := s.listTools(t, s.intakeAgentToken(), nil)
	if len(resp.toolNames()) == 0 {
		t.Fatalf("before %s, the intake agent's tools/list held no tools, so a refusal after it would prove nothing. %s", what, resp.show())
	}
}

// wantFailedClosed sends a tools/list, then a tools/call for search_cases, each with
// the intake agent's valid token, and wants the list to hold no tools or be an
// error, the call to be refused, each within 1 second, and no tools/call at the
// stub case system.
func (s *stack) wantFailedClosed(t *testing.T) {
	t.Helper()
	token := s.intakeAgentToken()
	mark := s.caseSystemMark(t)

	listed := s.listTools(t, token, nil)
	if names := listed.toolNames(); len(names) > 0 {
		t.Errorf("the list holds %q, want no tools or an error", names)
	}
	if listed.elapsed > time.Second {
		t.Errorf("the list took %v, want at most 1 s", listed.elapsed.Round(time.Millisecond))
	}

	called := s.callTool(t, token, "search_cases", searchArguments, nil)
	if !called.refused() {
		t.Errorf("the call for search_cases went through, %s", called.show())
	}
	if called.elapsed > time.Second {
		t.Errorf("the call took %v, want at most 1 s", called.elapsed.Round(time.Millisecond))
	}

	if calls := toolCalls(s.caseSystemSince(t, mark)); len(calls) > 0 {
		t.Errorf("the stub case system received tools/call for %q, want none", calls)
	}
}

// Requirement: Every tool call is decided once, and recorded.
func TestEveryToolCallIsDecidedOnceAndRecorded(t *testing.T) {
	t.Run("three calls", func(t *testing.T) {
		s := endToEnd(t)
		token := s.intakeAgentToken()
		caseMark := s.caseSystemMark(t)
		rowMark := s.decisionMark(t)

		s.listTools(t, token, nil)
		s.callTool(t, token, "search_cases", searchArguments, nil)
		s.callTool(t, token, "send_case_file", sendArguments, nil)
		update := s.callTool(t, token, "update_case", updateArguments, nil)

		byResource := map[string][]decisionRow{}
		for _, row := range s.decisionsSince(t, rowMark, 2) {
			byResource[row.resource] = append(byResource[row.resource], row)
		}
		search := byResource["case-system.search-cases"]
		if len(search) != 1 || search[0].result != "allow" {
			t.Errorf("rows for case-system.search-cases: %v, want one allow row", search)
		}
		send := byResource["case-system.send-case-file"]
		if len(send) != 1 || send[0].result != "deny" {
			t.Errorf("rows for case-system.send-case-file: %v, want one deny row", send)
		}
		updates := byResource["case-system.update-case"]
		if len(updates) > 1 || len(updates) == 1 && updates[0].result != "pending" {
			t.Errorf("rows for case-system.update-case: %v, want at most one, whose result is pending", updates)
		}
		for _, resource := range slices.Sorted(maps.Keys(byResource)) {
			switch resource {
			case "case-system.search-cases", "case-system.send-case-file", "case-system.update-case":
			default:
				t.Errorf("rows for %q: %v, want none, because a tools/list writes none and nothing else was called", resource, byResource[resource])
			}
		}

		if !update.refused() || update.words() == "" {
			t.Errorf("update_case wasn't refused with a reason, %s", update.show())
		}
		if calls := toolCalls(s.caseSystemSince(t, caseMark)); !slices.Equal(calls, []string{"search_cases"}) {
			t.Errorf("the stub case system received tools/call for %q, want only search_cases", calls)
		}
	})
}
