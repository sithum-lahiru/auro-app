package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/auth"
)

func TestEveryOperationHasARole(t *testing.T) {
	ops := reflect.TypeFor[generated.StrictServerInterface]()
	for i := range ops.NumMethod() {
		if name := ops.Method(i).Name; roleTable[name].roles == nil && !roleTable[name].anySession {
			t.Errorf("%s has no entry in roleTable", name)
		}
	}
	for name := range roleTable {
		if _, ok := ops.MethodByName(name); !ok {
			t.Errorf("roleTable has %s, which isn't an operation", name)
		}
	}
}

func TestRequireRole(t *testing.T) {
	reached := func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) { return "reached", nil }
	for _, c := range []struct {
		name      string
		operation string
		roles     []string
		want      bool
	}{
		{"a role the operation names", "DecisionsList", []string{"approver", "auditor"}, true},
		{"no role the operation names", "DecisionsList", []string{"approver"}, false},
		{"any session where any is allowed", "GetMe", nil, true},
		{"an operation the table doesn't name", "ApproveEverything", []string{"admin"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := withSession(t.Context(), auth.Session{Roles: c.roles})
			rec := httptest.NewRecorder()
			got, err := requireRole(reached, c.operation)(ctx, rec, httptest.NewRequest(http.MethodGet, "/api/v1/x", nil), nil)
			if err != nil {
				t.Fatal(err)
			}
			if c.want && got != "reached" {
				t.Errorf("refused with %d %s", rec.Code, rec.Body)
			}
			if !c.want && (got != nil || rec.Code != http.StatusForbidden) {
				t.Errorf("let through, or answered %d %s", rec.Code, rec.Body)
			}
		})
	}
}
