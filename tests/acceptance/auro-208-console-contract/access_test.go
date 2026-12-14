//go:build acceptance

package rulesandagents

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// newOperation is one of the four operations this change adds, as a request a
// test can make. contractPath is its key under paths in the contract.
type newOperation struct {
	name         string
	path         string
	contractPath string
}

// newOperations are the four, with the detail on case-files-stay-in-the-agency,
// the key the delta's "an approver" names. Neither refusal reads the database,
// so the key needs no row behind it.
var newOperations = []newOperation{
	{"Rules_list", "/api/v1/rules", "/api/v1/rules"},
	{"Rules_get", "/api/v1/rules/case-files-stay-in-the-agency", "/api/v1/rules/{key}"},
	{"Agents_list", "/api/v1/agents", "/api/v1/agents"},
	{"McpServers_list", "/api/v1/mcp-servers", "/api/v1/mcp-servers"},
}

// Requirement: Who reads the rules, agents and MCP servers.
//
// "the readers before the operations are served" and "the role table has no
// leftovers" are unit tests, and the tickets that serve the operations replace
// the 503 stubs, so they aren't here.
func TestWhoReadsTheRulesAgentsAndMCPServers(t *testing.T) {
	t.Run("no session", func(t *testing.T) {
		doc := openAPI(t)
		e := newEnv(t)
		for _, op := range newOperations {
			t.Run(op.name, func(t *testing.T) {
				wantInContract(t, doc, op)
				what := "GET " + op.path + " without a session"
				resp := e.get(t, op.path, "")
				wantProblem(t, what, resp, http.StatusUnauthorized, "no-session")
				wantNoData(t, what, resp)
			})
		}
	})

	t.Run("an approver", func(t *testing.T) {
		doc := openAPI(t)
		e := newEnv(t)
		cookie := e.signIn(t, "Lena Brandt", "approver")
		wantOnlyRoles(t, e, cookie, []string{"approver"})

		for _, op := range newOperations {
			t.Run(op.name, func(t *testing.T) {
				wantInContract(t, doc, op)
				resp := e.get(t, op.path, cookie)
				wantProblem(t, "GET "+op.path+" as an approver", resp, http.StatusForbidden, "no-role")
			})
		}
	})
}

// wantInContract wants op in the committed contract. Without it, a refusal
// proves nothing: the handler refuses any path without a session.
func wantInContract(t *testing.T, doc map[string]any, op newOperation) {
	t.Helper()
	if _, ok := lookup(doc, "paths", op.contractPath, "get"); !ok {
		t.Fatalf("api/openapi/openapi.yaml has no GET %s, so a refusal of %s proves nothing", op.contractPath, op.path)
	}
}

// wantOnlyRoles wants the session's /api/v1/me to hold exactly roles, so a 403
// comes from the operation's role table, not from a session that lost its role.
func wantOnlyRoles(t *testing.T, e *env, cookie string, roles []string) {
	t.Helper()
	resp := e.get(t, "/api/v1/me", cookie)
	if resp.status != http.StatusOK {
		t.Fatalf("/api/v1/me answered %d for the session, want 200:\n%s\nlog:\n%s", resp.status, resp.body, e.log.String())
	}
	var me struct {
		Roles []string `json:"roles"`
	}
	if err := json.Unmarshal(resp.body, &me); err != nil {
		t.Fatalf("/api/v1/me's body is not a Me: %v\n%s", err, resp.body)
	}
	got := slices.Sorted(slices.Values(me.Roles))
	if want := slices.Sorted(slices.Values(roles)); !slices.Equal(got, want) {
		t.Fatalf("the session's roles are %q, want exactly %q", got, want)
	}
}
