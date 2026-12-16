//go:build acceptance

package registryapi

import (
	"net/http"
	"testing"
)

// fourOperations are the requirement's four, with the detail on
// case-files-stay-in-the-agency, the key the delta's "an approver" names. The
// refusals come before any handler runs, so the key needs no row behind it.
var fourOperations = []struct{ name, path string }{
	{"Rules_list", "/api/v1/rules"},
	{"Rules_get", "/api/v1/rules/case-files-stay-in-the-agency"},
	{"Agents_list", agentsPath},
	{"McpServers_list", mcpServersPath},
}

// servedOperations are the two of the four this change serves.
var servedOperations = []struct{ name, path string }{
	{"Agents_list", agentsPath},
	{"McpServers_list", mcpServersPath},
}

// Requirement: Who reads the rules, agents and MCP servers.
//
// "the readers before the operations are served" and "the role table has no
// leftovers" are unit tests, so they aren't here. "no session" and "an approver"
// are AURO-208's locked scenarios too, there on an empty api.Server. Here they
// run on the served one, over the seeded database.
func TestWhoReadsTheRulesAgentsAndMCPServers(t *testing.T) {
	t.Run("no session", func(t *testing.T) {
		e := newEnv(t)
		for _, op := range fourOperations {
			t.Run(op.name, func(t *testing.T) {
				what := "GET " + op.path + " without a session"
				resp := e.get(t, op.path, nil)
				wantProblem(t, what, resp, http.StatusUnauthorized, "no-session")
				wantNoData(t, what, resp)
			})
		}
	})

	t.Run("an approver", func(t *testing.T) {
		e := newEnv(t)
		s := e.approver(t)
		wantOnlyRoles(t, e, s)
		for _, op := range fourOperations {
			t.Run(op.name, func(t *testing.T) {
				resp := e.get(t, op.path, &s)
				wantProblem(t, "GET "+op.path+" as "+s.who, resp, http.StatusForbidden, "no-role")
			})
		}
	})

	t.Run("the readers once agents and MCP servers are served", func(t *testing.T) {
		e := newEnv(t)
		for _, s := range []session{e.admin(t), e.auditor(t)} {
			wantOnlyRoles(t, e, s)
			for _, op := range servedOperations {
				t.Run(s.roles[0]+" "+op.name, func(t *testing.T) {
					e.page(t, op.path, s) // 200, application/json, and an items array
				})
			}
		}
	})
}
