//go:build acceptance

package apiconventions

import (
	"net/http"
	"slices"
	"testing"
)

// Requirement: Every error under /api/ is a Problem. Each scenario runs on its own
// handler, with the request harness_test.go names after it.
func TestEveryErrorUnderAPIIsAProblem(t *testing.T) {
	t.Run("no session", func(t *testing.T) {
		wantProblem(t, noSession(t, newEnv(t)), http.StatusUnauthorized, "no-session")
	})

	t.Run("no role", func(t *testing.T) {
		wantProblem(t, noRole(t, newEnv(t)), http.StatusForbidden, "no-role")
	})

	t.Run("an unknown path", func(t *testing.T) {
		wantProblem(t, unknownPath(t, newEnv(t)), http.StatusNotFound, "not-found")
	})

	t.Run("a wrong method", func(t *testing.T) {
		resp := wrongMethod(t, newEnv(t))
		wantProblem(t, resp, http.StatusMethodNotAllowed, "method-not-allowed")
		if allow := headerTokens(resp.header, "Allow"); !slices.Equal(allow, []string{"GET"}) {
			t.Errorf("Allow is %q, want GET", resp.header.Values("Allow"))
		}
	})

	t.Run("a cross-site write", func(t *testing.T) {
		e := newEnv(t)
		wantProblem(t, crossSiteWrite(t, e, e.admin(t)), http.StatusForbidden, "cross-origin")
	})

	t.Run("the database fails", func(t *testing.T) {
		e := newEnv(t)
		wantProblem(t, databaseFails(t, e, e.admin(t)), http.StatusServiceUnavailable, "unavailable")
	})
}
