package api_test

import (
	"net/http"
	"testing"
)

// AURO-208's rules operations before they're served. AURO-165 serves them, and
// deletes this file with unbuilt.go.

func TestAURO208BeforeServed(t *testing.T) {
	f := newFixture(t, publicURL)
	for _, role := range []string{"admin", "auditor"} {
		t.Run("the readers before the operations are served/"+role, func(t *testing.T) {
			b := f.browser()
			b.signIn(t, role)
			for _, path := range []string{
				"/api/v1/rules",
				"/api/v1/rules/case-files-stay-in-the-agency",
			} {
				if got := wantProblemType(t, b.get(path), http.StatusServiceUnavailable); got != "unavailable" {
					t.Errorf("%s as %s: the Problem's type is %q, want unavailable", path, role, got)
				}
			}
		})
	}
}
