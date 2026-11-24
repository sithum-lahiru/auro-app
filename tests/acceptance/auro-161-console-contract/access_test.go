//go:build acceptance

package consolecontract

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

// newOperations are the four, with the detail on privacy-act-starter, one of the
// Northwind seed's three active policies. Neither refusal reads the database, so
// the key needs no row behind it.
var newOperations = []newOperation{
	{"Policies_list", "/api/v1/policies", "/api/v1/policies"},
	{"Policies_get", "/api/v1/policies/privacy-act-starter", "/api/v1/policies/{key}"},
	{"getSummary", "/api/v1/summary", "/api/v1/summary"},
	{"getDeployment", "/api/v1/deployment", "/api/v1/deployment"},
}

// Requirement: The new operations need a session and a role.
//
// "closed until served" and "unbuilt handlers" are unit tests, and AURO-162
// replaces both, so they aren't here.
func TestTheNewOperationsNeedASessionAndARole(t *testing.T) {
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

		// The policy list, the policy detail and the summary. The deployment is
		// for anyone with a role, so an approver isn't refused it once AURO-162
		// serves it.
		for _, op := range newOperations[:3] {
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
