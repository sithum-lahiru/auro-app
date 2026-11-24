package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// AURO-161's operations before AURO-162 serves them. AURO-162 deletes this file
// with unbuilt.go, and its delta removes the three scenarios it covers.

func TestAURO161BeforeAURO162(t *testing.T) {
	f := newFixture(t, publicURL)
	everyRole, approver := f.browser(), f.browser()
	everyRole.signIn(t, "admin", "approver", "auditor")
	approver.signIn(t, "approver")

	t.Run("closed until served", func(t *testing.T) {
		for _, path := range []string{
			"/api/v1/policies",
			"/api/v1/policies/privacy-act-starter",
			"/api/v1/summary",
			"/api/v1/deployment",
		} {
			if got := unbuiltProblem(t, everyRole.get(path), http.StatusForbidden); got != "no-role" {
				t.Errorf("%s: the Problem's type is %q, want no-role", path, got)
			}
		}
	})

	t.Run("statuses before AURO-162", func(t *testing.T) {
		resp := approver.get("/api/v1/approvals?statuses=approved&statuses=denied")
		if got := unbuiltProblem(t, resp, http.StatusServiceUnavailable); got != "unavailable" {
			t.Errorf("the Problem's type is %q, want unavailable", got)
		}
	})

	t.Run("unbuilt handlers", func(t *testing.T) {
		srv, ctx := &api.Server{}, context.Background()
		answers := map[string]func() (any, error){
			"PoliciesList": func() (any, error) { return srv.PoliciesList(ctx, generated.PoliciesListRequestObject{}) },
			"PoliciesGet": func() (any, error) {
				return srv.PoliciesGet(ctx, generated.PoliciesGetRequestObject{Key: "privacy-act-starter"})
			},
			"GetSummary":    func() (any, error) { return srv.GetSummary(ctx, generated.GetSummaryRequestObject{}) },
			"GetDeployment": func() (any, error) { return srv.GetDeployment(ctx, generated.GetDeploymentRequestObject{}) },
		}
		for name, answer := range answers {
			got, err := answer()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			var status int
			var p generated.Problem
			switch r := got.(type) {
			case generated.PoliciesListdefaultApplicationProblemPlusJSONResponse:
				status, p = r.StatusCode, r.Body
			case generated.PoliciesGetdefaultApplicationProblemPlusJSONResponse:
				status, p = r.StatusCode, r.Body
			case generated.GetSummarydefaultApplicationProblemPlusJSONResponse:
				status, p = r.StatusCode, r.Body
			case generated.GetDeploymentdefaultApplicationProblemPlusJSONResponse:
				status, p = r.StatusCode, r.Body
			default:
				t.Fatalf("%s answered %T, want its Problem response", name, got)
			}
			if status != http.StatusServiceUnavailable || p.Type == nil || *p.Type != "unavailable" {
				t.Errorf("%s answered %d %+v, want 503 unavailable", name, status, p)
			}
		}
	})
}

// unbuiltProblem checks resp is a Problem with the status given, and returns its type.
func unbuiltProblem(t *testing.T, resp *http.Response, status int) string {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("answered %d, want %d", resp.StatusCode, status)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("the %d's Content-Type is %q, want application/problem+json", status, got)
	}
	var p struct {
		Type  string          `json:"type"`
		Items json.RawMessage `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Items != nil {
		t.Errorf("the %d carries items: %s", status, p.Items)
	}
	return p.Type
}
