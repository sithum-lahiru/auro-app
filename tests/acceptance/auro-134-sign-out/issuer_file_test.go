//go:build acceptance

package signout

import (
	"testing"
)

// Requirement: An issuer may ask for the ID token at sign-out. "the registry
// starts" is e.start's wait for /healthz: a registry that refuses the file
// fails the test there, with its output.
func TestAnIssuerMayAskForTheIDTokenAtSignOut(t *testing.T) {
	e := newEnv(t)

	t.Run("the issuer asks for it", func(t *testing.T) {
		r := e.start(t, setup{file: idTokenFile})
		b := r.browser()
		s := b.signIn(t, person(newSubject(), nil))
		stored := storedHints(t, e.db, s.cookie).idToken
		if stored == nil {
			t.Fatal("after a sign-in with id_token_hint: true, auth.session.id_token is null, so no ID token was stored at sign-in")
		}

		q := r.wantEndSession(t, b.signOut(t))
		switch got := q.Get("id_token_hint"); {
		case !q.Has("id_token_hint"):
			t.Error("the Location carries no id_token_hint")
		case got != *stored:
			t.Errorf("the Location's id_token_hint is %d characters and not the ID token stored at sign-in (%d characters)",
				len(got), len(*stored))
		}
	})

	t.Run("the issuer doesn't ask for it", func(t *testing.T) {
		// With no hint settings, and as Entra's file has it, with a logout hint
		// claim named and the token carrying it.
		for _, c := range []struct {
			name string
			file issuerFile
		}{
			{"no hint settings", plainFile},
			{"a logout hint claim only", hintFile},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := e.start(t, setup{file: c.file})
				b := r.browser()
				b.signIn(t, person(newSubject(), map[string]any{"login_hint": newHint()}))

				q := r.wantEndSession(t, b.signOut(t))
				if q.Has("id_token_hint") {
					t.Error("the Location carries id_token_hint, want none")
				}
				lines := r.waitForEvents(t, "auth.signed_out", 1)
				if len(lines) != 1 {
					t.Fatalf("%d lines whose msg is auth.signed_out, want 1:\n%s", len(lines), r.tail())
				}
				if got, ok := lines[0]["id_token_hint"].(bool); !ok || got {
					t.Errorf("the auth.signed_out line's id_token_hint is %v, want false", lines[0]["id_token_hint"])
				}
			})
		}
	})
}

// Requirement: An issuer may name a logout hint claim.
func TestAnIssuerMayNameALogoutHintClaim(t *testing.T) {
	e := newEnv(t)

	t.Run("the claim is named", func(t *testing.T) {
		r := e.start(t, setup{file: issuerFile{claims: entraClaims}})
		hint := newHint()
		s := r.browser().signIn(t, person(newSubject(), map[string]any{"oid": newSubject(), "login_hint": hint}))
		if h := storedHints(t, e.db, s.cookie); h.logoutHint == nil || *h.logoutHint != hint {
			t.Errorf("auth.session.logout_hint is %s, want %q", show(h.logoutHint), hint)
		}
	})

	t.Run("a logout hint that isn't a string", func(t *testing.T) {
		r := e.start(t, setup{file: hintFile})
		for _, c := range []struct {
			name  string
			value any
		}{
			{"a list", []string{"northwind-hint-0001"}},
			{"a number", 1001},
			{"an object", map[string]any{"value": "northwind-hint-0001"}},
		} {
			t.Run(c.name, func(t *testing.T) {
				// signIn fails the test unless the sign-in succeeds.
				s := r.browser().signIn(t, person(newSubject(), map[string]any{"login_hint": c.value}))
				if h := storedHints(t, e.db, s.cookie); h.logoutHint != nil {
					t.Errorf("auth.session.logout_hint is %s, want null", show(h.logoutHint))
				}
			})
		}
	})
}
