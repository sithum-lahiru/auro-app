package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
)

// The deployment (AURO-162): its name when set, nothing when not, and every role
// may read it.
func TestDeployment(t *testing.T) {
	read := func(t *testing.T, srv *api.Server, roles ...string) (int, map[string]json.RawMessage) {
		t.Helper()
		b := newServingFixture(t, publicURL, nil, srv).browser()
		b.signIn(t, roles...)
		resp := b.get("/api/v1/deployment")
		var body map[string]json.RawMessage
		if resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
		}
		return resp.StatusCode, body
	}

	t.Run("set and unset", func(t *testing.T) {
		// Each read must be a 200 first: a deployment that errors with no name set
		// has no organisationName either (Thahsan, #435).
		status, set := read(t, &api.Server{OrganisationName: "Northwind Housing Agency"}, "auditor")
		if status != http.StatusOK {
			t.Fatalf("set: answered %d, want 200", status)
		}
		if got := string(set["organisationName"]); got != `"Northwind Housing Agency"` {
			t.Errorf("set: organisationName is %s, want \"Northwind Housing Agency\"", got)
		}
		status, unset := read(t, &api.Server{}, "auditor")
		if status != http.StatusOK {
			t.Fatalf("unset: answered %d, want 200", status)
		}
		if v, ok := unset["organisationName"]; ok {
			t.Errorf("unset: organisationName is %s, want no such property", v)
		}
	})

	t.Run("each role", func(t *testing.T) {
		srv := &api.Server{OrganisationName: "Northwind Housing Agency"}
		for _, role := range []string{"admin", "approver", "auditor"} {
			if status, _ := read(t, srv, role); status != http.StatusOK {
				t.Errorf("%s: answered %d, want 200", role, status)
			}
		}
		noRole := newServingFixture(t, publicURL, nil, srv).browser()
		noRole.signIn(t)
		if status, typ := problemType(t, noRole.get("/api/v1/deployment")); status != http.StatusForbidden || typ != "no-role" {
			t.Errorf("no role: answered %d %q, want 403 no-role", status, typ)
		}
	})
}
