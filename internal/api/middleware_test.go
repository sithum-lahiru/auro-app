package api

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/auth"
)

func TestSessionCaller(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/me", nil)
	if _, _, ok := SessionCaller(r); ok {
		t.Error("a request with no session has a caller")
	}

	want := auth.Session{PrincipalID: uuid.Must(uuid.NewV7()), Roles: []string{"approver"}}
	r = r.WithContext(withSession(r.Context(), want))
	id, roles, ok := SessionCaller(r)
	if !ok || id != want.PrincipalID || !slices.Equal(roles, want.Roles) {
		t.Errorf("got %v %v %v", id, roles, ok)
	}
}
