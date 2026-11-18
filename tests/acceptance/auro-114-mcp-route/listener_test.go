//go:build acceptance

package mcproute

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"testing"
)

// Requirement: The MCP route has its own listener, behind the caller check.
func TestTheMCPRouteHasItsOwnListenerBehindTheCallerCheck(t *testing.T) {
	t.Run("the listeners", func(t *testing.T) {
		for _, file := range configFiles {
			doc := parseYAML(t, file)
			gateways, ok := doc["gateways"].(map[string]any)
			if !ok {
				t.Errorf("%s has no gateways mapping", file)
				continue
			}
			if names := slices.Sorted(maps.Keys(gateways)); !slices.Equal(names, []string{"default", "mcp"}) {
				t.Errorf("%s's gateways are %q, want exactly default and mcp", file, names)
			}
			for name, port := range map[string]string{"default": "4000", "mcp": "4002"} {
				if got := fmt.Sprint(dig(gateways, name, "port")); got != port {
					t.Errorf("%s's gateways.%s.port is %s, want %s", file, name, got, port)
				}
			}

			listener, _ := gateways["mcp"].(map[string]any)
			model, _ := gateways["default"].(map[string]any)
			for _, key := range []string{"jwtAuth", "authorization"} {
				switch {
				case listener[key] == nil:
					t.Errorf("%s's gateways.mcp has no %s, want gateways.default's", file, key)
				case !reflect.DeepEqual(listener[key], model[key]):
					t.Errorf("%s's gateways.mcp.%s is %v, want gateways.default's, %v", file, key, listener[key], model[key])
				}
			}
			for _, key := range []string{"extAuthz", "extProc"} {
				if _, set := listener[key]; set {
					t.Errorf("%s's gateways.mcp sets %s, want none", file, key)
				}
			}

			if got := dig(doc, "llm", "gateways"); !slices.Equal(stringList(got), []string{"default"}) {
				t.Errorf("%s's llm.gateways is %v, want exactly [default]", file, got)
			}
			if got := dig(doc, "mcp", "gateways"); !slices.Equal(stringList(got), []string{"mcp"}) {
				t.Errorf("%s's mcp.gateways is %v, want exactly [mcp]", file, got)
			}
		}
	})

	t.Run("each listener serves only its own traffic", func(t *testing.T) {
		s := endToEnd(t)
		token := s.intakeAgentToken()
		mark := s.caseSystemMark(t)

		chat := s.post(t, s.mcpBase+"/v1/chat/completions", map[string]any{
			"model":    "model-x",
			"messages": []any{map[string]any{"role": "user", "content": "Say hello to the Northwind Housing Agency's tenancy team."}},
		}, bearer(token))
		if dig(decodeJSON(chat.body), "choices") != nil {
			t.Errorf("a Chat Completions request for model-x on port 4002 got a model's reply, %s", chat.show())
		}

		listed := s.mcp(t, s.modelBase, token, "tools/list", nil, nil)
		if dig(listed.message, "result", "tools") != nil {
			t.Errorf("an MCP tools/list on port 4000 got a tool list, %s", listed.show())
		}

		if got := s.caseSystemSince(t, mark); len(got) > 0 {
			t.Errorf("the stub case system received %s, want no request", describe(got))
		}
	})
}

// Requirement: A call without a valid token is refused.
func TestACallWithoutAValidTokenIsRefused(t *testing.T) {
	t.Run("no token", func(t *testing.T) {
		s := endToEnd(t)
		mark := s.caseSystemMark(t)

		resp := s.mcp(t, s.mcpBase, "", "initialize", initializeParams(), nil)
		if resp.status != http.StatusUnauthorized {
			t.Errorf("an initialize with no authorization header answered %s, want HTTP 401", resp.show())
		}
		if got := s.caseSystemSince(t, mark); len(got) > 0 {
			t.Errorf("the stub case system received %s, want no request", describe(got))
		}
	})

	t.Run("no agent claim", func(t *testing.T) {
		s := endToEnd(t)
		mark := s.caseSystemMark(t)

		resp := s.listTools(t, s.noAgentClaimToken(), nil)
		if resp.status != http.StatusForbidden {
			t.Errorf("a tools/list with a valid token that has no azp answered %s, want HTTP 403", resp.show())
		}
		if got := s.caseSystemSince(t, mark); len(got) > 0 {
			t.Errorf("the stub case system received %s, want no request", describe(got))
		}
	})
}
