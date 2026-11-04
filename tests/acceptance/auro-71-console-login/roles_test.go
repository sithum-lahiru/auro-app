//go:build acceptance

package consolelogin

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// Requirement: Roles are a closed set.
func TestRolesAreAClosedSet(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	t.Run("an unknown role", func(t *testing.T) {
		s := r.browser().signIn(t, "", person(newSubject(), map[string]any{"roles": []string{"admin", "superuser"}}))
		if got := readSession(t, e.db, s.cookie).roles; !slices.Equal(got, []string{"admin"}) {
			t.Errorf("auth.session.roles is %q, want exactly {admin}", got)
		}
	})

	t.Run("no roles", func(t *testing.T) {
		b := r.browser()
		s := b.signIn(t, "", person(newSubject(), nil))
		if got := readSession(t, e.db, s.cookie).roles; len(got) != 0 {
			t.Errorf("auth.session.roles is %q, want empty", got)
		}
		me := b.get(t, "/api/me")
		wantStatus(t, me, http.StatusOK)
		var body struct {
			Roles *[]string `json:"roles"`
		}
		if err := json.Unmarshal(me.body, &body); err != nil {
			t.Fatalf("/api/me's body is not JSON: %v\n%s", err, me.body)
		}
		if body.Roles == nil || len(*body.Roles) != 0 {
			t.Errorf("/api/me answered %s, want roles: []", me.body)
		}
	})

	t.Run("the claim's name is per issuer", func(t *testing.T) {
		byOID := e.start(t, setup{claims: claimNames{subject: "oid", name: "name", roles: "roles", groups: "groups"}})
		sub, oid := "northwind-sub-"+randomString(9), "northwind-oid-"+randomString(9)
		byOID.browser().signIn(t, "", tokenSpec{claims: map[string]any{"sub": sub, "oid": oid}})

		if n := identityCount(t, e.db, byOID.issuer.url, oid); n != 1 {
			t.Errorf("%d identities with the oid as their subject, want 1", n)
		}
		if n := identityCount(t, e.db, byOID.issuer.url, sub); n != 0 {
			t.Errorf("%d identities with the sub as their subject, want none", n)
		}
	})
}
