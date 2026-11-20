//go:build acceptance

package signout

import (
	"net/http"
	"slices"
	"testing"
)

// Requirement: Sign-out ends both sessions. "signing out with no session" and
// "logout is not a GET" are word for word what AURO-71 locked, so they stay with
// its tests. "an issuer with no end-session endpoint" is too, but design.md's
// test strategy locks it again here, with both hints stored.
func TestSignOutEndsBothSessions(t *testing.T) {
	e := newEnv(t)

	t.Run("signing out", func(t *testing.T) {
		r := e.start(t, setup{file: idTokenFile})
		b := r.browser()
		s := b.signIn(t, person(newSubject(), nil))
		stored := storedHints(t, e.db, s.cookie).idToken
		if stored == nil {
			t.Fatal("after a sign-in with id_token_hint: true, auth.session.id_token is null, so there is no ID token to send")
		}

		out := b.signOut(t)
		q := r.wantEndSession(t, out)
		switch got := q.Get("id_token_hint"); {
		case !q.Has("id_token_hint"):
			t.Error("the Location carries no id_token_hint")
		case got != *stored:
			t.Errorf("the Location's id_token_hint is %d characters and not the ID token stored at sign-in (%d characters)",
				len(got), len(*stored))
		}
		if sessionExists(t, e.db, s.cookie) {
			t.Error("the auth.session row is still there")
		}
		if !out.resp.clears(sessionCookie) {
			t.Errorf("the session cookie was not cleared; Set-Cookie: %q", out.resp.header.Values("Set-Cookie"))
		}

		old := r.browser()
		old.setCookie(sessionCookie, s.cookie)
		if me := old.get(t, "/api/v1/me"); me.status != http.StatusUnauthorized {
			t.Errorf("the old cookie gets %d from /api/v1/me, want 401", me.status)
		}
	})

	t.Run("signing out with a logout hint", func(t *testing.T) {
		// Both with the ID token, as Keycloak with the claim named would send, and
		// without it, as Entra's file asks.
		for _, c := range []struct {
			name string
			file issuerFile
		}{
			{"with id_token_hint", bothFile},
			{"without id_token_hint", hintFile},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := e.start(t, setup{file: c.file})
				b := r.browser()
				s := b.signIn(t, person(newSubject(), map[string]any{"login_hint": "northwind-hint-0001"}))
				h := storedHints(t, e.db, s.cookie)
				if h.logoutHint == nil || *h.logoutHint != "northwind-hint-0001" {
					t.Fatalf("the session's logout_hint is %s, want \"northwind-hint-0001\", so this says nothing about sign-out",
						show(h.logoutHint))
				}

				q := r.wantEndSession(t, b.signOut(t))
				if got := q["logout_hint"]; !slices.Equal(got, []string{"northwind-hint-0001"}) {
					t.Errorf("the Location's logout_hint is %q, want exactly [\"northwind-hint-0001\"]", got)
				}
				if c.file.idTokenHint {
					if h.idToken == nil {
						t.Fatal("after a sign-in with id_token_hint: true, auth.session.id_token is null")
					}
					if got := q.Get("id_token_hint"); got != *h.idToken {
						t.Errorf("the Location's id_token_hint is %d characters and not the ID token stored at sign-in", len(got))
					}
				}
			})
		}
	})

	t.Run("a session with no hints", func(t *testing.T) {
		// The issuer asks for both hints, so only the row decides that none is sent.
		r := e.start(t, setup{file: bothFile})
		owner := r.browser().signIn(t, person(newSubject(), map[string]any{"login_hint": newHint()}))
		principal, identity := sessionOwner(t, e.db, owner.cookie)

		// A live session row written as the registry wrote one before this change:
		// with none of the new columns, so both are null.
		cookie := randomString(32)
		mustExec(t, e.db, `
			INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at)
			VALUES ($1, $2, $3, '{}', now(), now() + interval '8 hours', now())`,
			sessionID(cookie), principal, identity)
		if h := storedHints(t, e.db, cookie); h.idToken != nil || h.logoutHint != nil {
			t.Fatalf("the row written without the new columns has id_token %s and logout_hint %s, want both null",
				show(h.idToken), show(h.logoutHint))
		}
		b := r.browser()
		b.setCookie(sessionCookie, cookie)
		if me := b.get(t, "/api/v1/me"); me.status != http.StatusOK {
			t.Fatalf("the row written as before this change gets %d from /api/v1/me, want 200, so it isn't a live session:\n%s",
				me.status, me.body)
		}

		q := r.wantEndSession(t, b.signOut(t))
		for _, name := range []string{"id_token_hint", "logout_hint"} {
			if q.Has(name) {
				t.Errorf("the Location carries %s, want neither id_token_hint nor logout_hint", name)
			}
		}
		if sessionExists(t, e.db, cookie) {
			t.Error("the auth.session row is still there")
		}
	})

	t.Run("an issuer with no end-session endpoint", func(t *testing.T) {
		bare := e.start(t, setup{issuer: newFakeIssuer(t, false), file: bothFile})
		b := bare.browser()
		s := b.signIn(t, person(newSubject(), map[string]any{"login_hint": newHint()}))
		if h := storedHints(t, e.db, s.cookie); h.idToken == nil || h.logoutHint == nil {
			t.Fatalf("the session holds id_token %t and logout_hint %t, want both, so its hints have somewhere to go",
				h.idToken != nil, h.logoutHint != nil)
		}

		resp := b.post(t, "/auth/logout")
		wantStatus(t, resp, http.StatusSeeOther)
		if got := bare.landing(resp); got != "/" {
			t.Errorf("redirected to %d characters starting %q, want /", len(got), prefix(got, 40))
		}
		if sessionExists(t, e.db, s.cookie) {
			t.Error("the auth.session row is still there")
		}
	})
}

// prefix is up to n bytes of s, so a failure message never prints a whole
// Location that may hold an ID token.
func prefix(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
