//go:build acceptance

package signout

import (
	"strings"
	"testing"
	"time"
)

// Requirement: Sessions live in Postgres and hold only what sign-out needs.
// "cookie attributes", "cookie attributes on HTTPS", "absolute expiry", "idle
// expiry", "a retired principal mid-session", "last seen is throttled" and "the
// database fails" are word for word what AURO-71 and AURO-85 locked, so they
// stay with those tests.
func TestSessionsLiveInPostgresAndHoldOnlyWhatSignOutNeeds(t *testing.T) {
	e := newEnv(t)

	t.Run("what is stored", func(t *testing.T) {
		r := e.start(t, setup{file: idTokenFile})
		s := r.browser().signIn(t, person(newSubject(), map[string]any{"name": "Jamie Ward"}))
		tokens := r.issuer.mustTokens(t, s.code)

		var idLength int
		var eightHours, emptyData bool
		var idToken *string
		err := e.db.Pool.QueryRow(t.Context(), `
			SELECT octet_length(id), expires_at - created_at = interval '8 hours', data = '{}'::jsonb, id_token
			FROM auth.session WHERE id = $1`, sessionID(s.cookie)).Scan(&idLength, &eightHours, &emptyData, &idToken)
		if err != nil {
			t.Fatalf("no auth.session row with an id_token column has the sha256 of the cookie as its id: %v", err)
		}
		if idLength != 32 {
			t.Errorf("auth.session.id is %d bytes, want 32", idLength)
		}
		if !eightHours {
			t.Error("expires_at is not exactly 8 hours after created_at")
		}
		if !emptyData {
			t.Error("data is not {}")
		}
		switch {
		case idToken == nil:
			t.Error("auth.session.id_token is null, want the ID token the token endpoint returned")
		case *idToken != tokens.idToken:
			t.Errorf("auth.session.id_token is %d characters and not the ID token the token endpoint returned (%d characters)",
				len(*idToken), len(tokens.idToken))
		}

		everywhere := databaseText(t, e.db)
		for what, value := range cookieForms(s.cookie) {
			if strings.Contains(everywhere, value) {
				t.Errorf("%s appears in the database", what)
			}
		}
		elsewhere := databaseText(t, e.db, "auth.session.id_token")
		for what, value := range idTokenForms(tokens.idToken) {
			if strings.Contains(elsewhere, value) {
				t.Errorf("%s appears in a column other than auth.session.id_token", what)
			}
		}
		if strings.Contains(everywhere, tokens.accessToken) {
			t.Error("the access token appears in the database")
		}
	})

	t.Run("no ID token without id_token_hint", func(t *testing.T) {
		// Without id_token_hint, before this change and as Entra's file has it,
		// with a logout hint claim named.
		for _, c := range []struct {
			name string
			file issuerFile
		}{
			{"no hint settings", plainFile},
			{"a logout hint claim only", hintFile},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := e.start(t, setup{file: c.file})
				s := r.browser().signIn(t, person(newSubject(), map[string]any{"login_hint": newHint()}))
				tokens := r.issuer.mustTokens(t, s.code)

				if h := storedHints(t, e.db, s.cookie); h.idToken != nil {
					t.Errorf("auth.session.id_token holds %d characters, want null", len(*h.idToken))
				}
				everywhere := databaseText(t, e.db)
				for what, value := range idTokenForms(tokens.idToken) {
					if strings.Contains(everywhere, value) {
						t.Errorf("%s appears in the database", what)
					}
				}
				if strings.Contains(everywhere, tokens.accessToken) {
					t.Error("the access token appears in the database")
				}
			})
		}
	})

	t.Run("the logout hint is stored", func(t *testing.T) {
		r := e.start(t, setup{file: hintFile})
		s := r.browser().signIn(t, person(newSubject(), map[string]any{"login_hint": "northwind-hint-0001"}))
		if h := storedHints(t, e.db, s.cookie); h.logoutHint == nil || *h.logoutHint != "northwind-hint-0001" {
			t.Errorf("auth.session.logout_hint is %s, want \"northwind-hint-0001\"", show(h.logoutHint))
		}
	})

	t.Run("no logout hint", func(t *testing.T) {
		for _, c := range []struct {
			name   string
			file   issuerFile
			claims map[string]any
		}{
			{"the issuer names no claim", plainFile, map[string]any{"login_hint": "northwind-hint-0001"}},
			{"the token has no such claim", hintFile, nil},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := e.start(t, setup{file: c.file})
				s := r.browser().signIn(t, person(newSubject(), c.claims))
				if h := storedHints(t, e.db, s.cookie); h.logoutHint != nil {
					t.Errorf("auth.session.logout_hint is %s, want null", show(h.logoutHint))
				}
			})
		}
	})

	t.Run("old sessions are cleaned up", func(t *testing.T) {
		r := e.start(t, setup{file: bothFile})
		owner := r.browser().signIn(t, person(newSubject(), nil))
		principal, identity := sessionOwner(t, e.db, owner.cookie)

		// An expired row holding both hints, as a sign-in 9 hours ago left it.
		now := time.Now()
		staleToken := r.issuer.sign(map[string]any{
			"iss": r.issuer.url, "aud": clientID, "sub": newSubject(),
			"iat": now.Add(-9 * time.Hour).Unix(), "exp": now.Add(-9*time.Hour + 5*time.Minute).Unix(),
		})
		staleHint := newHint()
		stale := sessionID("northwind-stale-" + randomString(16))
		mustExec(t, e.db, `
			INSERT INTO auth.session (id, principal_id, identity_id, roles, created_at, expires_at, last_seen_at, id_token, logout_hint)
			VALUES ($1, $2, $3, '{}', now() - interval '9 hours', now() - interval '1 hour', now() - interval '2 hours', $4, $5)`,
			stale, principal, identity, staleToken, staleHint)

		r.browser().signIn(t, person(newSubject(), nil))

		if n := countRows(t, e.db, `SELECT count(*) FROM auth.session WHERE id = $1`, stale); n != 0 {
			t.Error("the expired session row is still there after a sign-in")
		}
		everywhere := databaseText(t, e.db)
		for what, value := range map[string]string{
			"the expired row's ID token":    staleToken,
			"the expired row's logout hint": staleHint,
		} {
			if strings.Contains(everywhere, value) {
				t.Errorf("%s is still in the database after a sign-in", what)
			}
		}
	})
}
