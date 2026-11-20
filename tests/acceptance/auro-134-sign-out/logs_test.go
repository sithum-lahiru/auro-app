//go:build acceptance

package signout

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Requirement: Logs carry no secrets. Each scenario runs its own registry, so its
// output holds only what the scenario did. "the other reasons" is word for word
// what AURO-71 locked, so it stays with its tests.
func TestLogsCarryNoSecrets(t *testing.T) {
	e := newEnv(t)

	t.Run("nothing secret in the output", func(t *testing.T) {
		// The issuer asks for both hints, and every token the issuer gives carries
		// a logout hint, so each value this change keeps passes through the
		// registry.
		r := e.start(t, setup{file: bothFile})
		iss := r.issuer
		secrets := map[string]string{"the client secret": iss.secret}
		keep := func(what, value string) {
			if value != "" {
				secrets[what] = value
			}
		}
		keepLogin := func(label string, l login) {
			keep(label+": state", l.state)
			keep(label+": nonce", l.nonce)
			keep(label+": login cookie", l.cookie)
			keep(label+": verifier", l.verifier(t))
		}
		keepExchange := func(label, code string) {
			keep(label+": authorization code", code)
			if tokens, ok := iss.tokensFor(code); ok {
				keep(label+": ID token", tokens.idToken)
				keep(label+": access token", tokens.accessToken)
			}
		}
		// claims are a person's claims, each value kept as a secret, with a fresh
		// logout hint.
		claims := func(label, name, email, group string) map[string]any {
			hint := newHint()
			keep(label+": logout hint", hint)
			keep(label+": display name", name)
			keep(label+": email", email)
			keep(label+": group value", group)
			return map[string]any{
				"name": name, "email": email, "groups": []string{group},
				"roles": []string{"approver"}, "login_hint": hint,
			}
		}

		// One successful sign-in, and its sign-out, which sends both hints.
		subject := newSubject()
		signedInClaims := claims("signed in", "Morgan Ashby", "morgan.ashby@northwind.test", "northwind-tenancy-leads")
		b := r.browser()
		s := b.signIn(t, person(subject, signedInClaims))
		keepLogin("signed in", s.login)
		keepExchange("signed in", s.code)
		keep("signed in: session cookie", s.cookie)
		q := r.wantEndSession(t, b.signOut(t))
		if !q.Has("id_token_hint") || !q.Has("logout_hint") {
			t.Errorf("the sign-out's Location carries id_token_hint %t and logout_hint %t, want both, so both pass through the registry",
				q.Has("id_token_hint"), q.Has("logout_hint"))
		}

		// bad_state: no login cookie matches the state.
		{
			b := r.browser()
			l := b.startLogin(t)
			code := iss.authorize(t, l.authURL, person(newSubject(), nil))
			wantStatus(t, b.callback(t, randomState(), code), http.StatusBadRequest)
			keepLogin("bad state", l)
			keep("bad state: authorization code", code)
		}

		// issuer_error
		{
			b := r.browser()
			l := b.startLogin(t)
			wantStatus(t, b.issuerError(t, l.state), http.StatusBadRequest)
			keepLogin("issuer error", l)
		}

		// exchange_failed: an altered verifier.
		{
			b := r.browser()
			l := b.startLogin(t)
			keepLogin("altered verifier", l)
			altered := randomState()
			b.setCookie(l.cookieName, l.tampered(t, "verifier", altered))
			code := iss.authorize(t, l.authURL, person(newSubject(), nil))
			wantStatus(t, b.callback(t, l.state, code), http.StatusBadRequest)
			keep("altered verifier: the verifier sent", altered)
			keep("altered verifier: authorization code", code)
		}

		// invalid_token: the wrong aud.
		{
			c := claims("invalid token", "Jordan Ellis", "jordan.ellis@northwind.test", "northwind-repairs-leads")
			c["aud"] = "northwind-other-client"
			l, code, cb := r.browser().attempt(t, person(newSubject(), c))
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("invalid token", l)
			keepExchange("invalid token", code)
		}

		// retired: the first person, now retired, signs in again.
		{
			retire(t, e.db, principalOf(t, e.db, iss.url, subject))
			l, code, cb := r.browser().attempt(t, person(subject, signedInClaims))
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("retired", l)
			keepExchange("retired", code)
		}

		// issuer_unreachable: the token endpoint stalls past the registry's 5 s
		// deadline.
		{
			iss.stall(true)
			l, code, cb := r.browser().attempt(t, person(newSubject(), nil))
			iss.stall(false)
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("issuer unreachable", l)
			keep("issuer unreachable: authorization code", code)
		}

		// database: the sign-in transaction fails.
		{
			regrant := func() { execLater(e.db, `GRANT INSERT ON auth.session TO auro_registry`) }
			t.Cleanup(regrant)
			mustExec(t, e.db, `REVOKE INSERT ON auth.session FROM auro_registry`)
			c := claims("database", "Riley Quinn", "riley.quinn@northwind.test", "northwind-lettings-leads")
			l, code, cb := r.browser().attempt(t, person(newSubject(), c))
			regrant()
			wantStatus(t, cb, http.StatusBadRequest)
			keepLogin("database", l)
			keepExchange("database", code)
		}

		// Let the seven refusals and the sign-out reach the output before reading it.
		r.waitForEvents(t, "auth.refused", 7)
		r.waitForEvents(t, "auth.signed_out", 1)
		out := r.output()
		for what, value := range secrets {
			if strings.Contains(out, value) {
				t.Errorf("the output holds %s", what)
			}
		}
	})

	t.Run("the events", func(t *testing.T) {
		// Each mix of hints in the Location, so each boolean is seen true and
		// false. The last has both hints stored, and no end-session endpoint to
		// send them to, so the sign-out goes to / with neither.
		withEndSession, withoutEndSession := e.issuer, newFakeIssuer(t, false)
		for _, c := range []struct {
			name            string
			issuer          *fakeIssuer
			file            issuerFile
			idToken, logout bool // the hints this case's Location carries
		}{
			{"both hints", withEndSession, bothFile, true, true},
			{"the ID token only", withEndSession, idTokenFile, true, false},
			{"the logout hint only", withEndSession, hintFile, false, true},
			{"neither hint", withEndSession, plainFile, false, false},
			{"no end-session endpoint", withoutEndSession, bothFile, false, false},
		} {
			t.Run(c.name, func(t *testing.T) {
				r := e.start(t, setup{issuer: c.issuer, file: c.file})
				subject := newSubject()
				b := r.browser()
				b.signIn(t, person(subject, map[string]any{"login_hint": newHint()}))
				principal := principalOf(t, e.db, r.issuer.url, subject)

				other := r.browser()
				l := other.startLogin(t)
				code := r.issuer.authorize(t, l.authURL, person(newSubject(), nil))
				wantStatus(t, other.callback(t, randomState(), code), http.StatusBadRequest)

				resp := b.post(t, "/auth/logout")
				wantStatus(t, resp, http.StatusSeeOther)
				loc, err := url.Parse(resp.header.Get("Location"))
				if err != nil {
					t.Fatalf("the sign-out's Location is not a URL: %v", err)
				}
				sent := map[string]bool{
					"id_token_hint": loc.Query().Has("id_token_hint"),
					"logout_hint":   loc.Query().Has("logout_hint"),
				}
				if sent["id_token_hint"] != c.idToken || sent["logout_hint"] != c.logout {
					t.Errorf("the Location carries id_token_hint %t and logout_hint %t, want %t and %t, so this case doesn't cover what it's named for",
						sent["id_token_hint"], sent["logout_hint"], c.idToken, c.logout)
				}

				for _, want := range []struct{ msg, key, value string }{
					{"auth.signed_in", "principal_id", principal},
					{"auth.refused", "reason", "bad_state"},
				} {
					lines := r.waitForEvents(t, want.msg, 1)
					if len(lines) != 1 {
						t.Errorf("%d lines whose msg is %s, want 1:\n%s", len(lines), want.msg, r.tail())
						continue
					}
					if got, _ := lines[0][want.key].(string); !strings.EqualFold(got, want.value) {
						t.Errorf("the %s line's %s is %v, want %s", want.msg, want.key, lines[0][want.key], want.value)
					}
				}

				lines := r.waitForEvents(t, "auth.signed_out", 1)
				if len(lines) != 1 {
					t.Fatalf("%d lines whose msg is auth.signed_out, want 1:\n%s", len(lines), r.tail())
				}
				for _, key := range []string{"id_token_hint", "logout_hint"} {
					got, ok := lines[0][key].(bool)
					switch {
					case !ok:
						t.Errorf("the auth.signed_out line's %s is %v, want a boolean", key, lines[0][key])
					case got != sent[key]:
						t.Errorf("the auth.signed_out line's %s is %t, but the Location %s it",
							key, got, map[bool]string{true: "carries", false: "doesn't carry"}[sent[key]])
					}
				}
			})
		}
	})
}
