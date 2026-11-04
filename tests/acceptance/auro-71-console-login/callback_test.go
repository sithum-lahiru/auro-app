//go:build acceptance

package consolelogin

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Requirement: Only a valid ID token signs someone in.
func TestOnlyAValidIDTokenSignsSomeoneIn(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	// failurePage is the page a callback with an unknown state gets.
	failurePage := func(t *testing.T) response {
		t.Helper()
		resp := r.browser().callback(t, randomState(), "northwind-code-unknown")
		wantStatus(t, resp, http.StatusBadRequest)
		return resp
	}

	t.Run("a good token", func(t *testing.T) {
		b := r.browser()
		l := b.startLogin(t, "/decisions")
		code := r.issuer.authorize(t, l.authURL, person(newSubject(), map[string]any{"name": "Robin Hale"}))
		cb := b.callback(t, l.state, code)
		wantStatus(t, cb, http.StatusFound)
		if got := r.landing(cb); got != "/decisions" {
			t.Errorf("landed on %q, want /decisions", got)
		}
		if !cb.sets(r.sessionCookieName()) {
			t.Errorf("no session cookie was set; Set-Cookie: %q", cb.header.Values("Set-Cookie"))
		}
		if !cb.clears(l.cookieName) {
			t.Errorf("the login cookie %s was not cleared; Set-Cookie: %q", l.cookieName, cb.header.Values("Set-Cookie"))
		}
	})

	t.Run("a bad token", func(t *testing.T) {
		with := func(how signing) func(string) tokenSpec {
			return func(subject string) tokenSpec {
				spec := person(subject, nil)
				spec.signing = how
				return spec
			}
		}
		claim := func(name string, value any) func(string) tokenSpec {
			return func(subject string) tokenSpec {
				return person(subject, map[string]any{name: value})
			}
		}
		for _, c := range []struct {
			name string
			spec func(subject string) tokenSpec
		}{
			{"signed by another key", with(signedByOtherKey)},
			{"alg none", with(signedNone)},
			{"HS256 signed with the client secret", with(signedHS256Secret)},
			{"the wrong iss", claim("iss", "http://127.0.0.1:1/realms/elsewhere")},
			{"the wrong aud", claim("aud", "northwind-other-client")},
			{"a past exp", claim("exp", time.Now().Add(-10*time.Minute).Unix())},
			{"the wrong nonce", claim("nonce", "northwind-other-nonce-"+randomString(12))},
			{"no subject", claim("sub", absent)},
		} {
			t.Run(c.name, func(t *testing.T) {
				before := sessionCount(t, e.db)
				_, code, cb := r.browser().attempt(t, c.spec(newSubject()))
				if len(r.issuer.tokensFor(code)) == 0 {
					t.Fatal("the registry never exchanged the code, so it never saw the token")
				}
				if cb.status != http.StatusBadRequest {
					t.Errorf("the callback answered %d, want 400", cb.status)
				}
				if cb.sets(r.sessionCookieName()) {
					t.Error("the callback set a session cookie")
				}
				if after := sessionCount(t, e.db); after != before {
					t.Errorf("auth.session went from %d rows to %d", before, after)
				}
			})
		}
	})

	t.Run("a bad state", func(t *testing.T) {
		t.Run("no login cookie matches it", func(t *testing.T) {
			b := r.browser()
			l := b.startLogin(t, "")
			code := r.issuer.authorize(t, l.authURL, person(newSubject(), nil))
			before := r.issuer.tokenRequestCount()
			wantStatus(t, b.callback(t, randomState(), code), http.StatusBadRequest)
			if after := r.issuer.tokenRequestCount(); after != before {
				t.Errorf("%d token requests reached the issuer, want none", after-before)
			}
		})
		t.Run("the cookie's state differs", func(t *testing.T) {
			b := r.browser()
			l := b.startLogin(t, "")
			code := r.issuer.authorize(t, l.authURL, person(newSubject(), nil))
			// The same first 8 characters, so the same cookie, holding another state.
			other := l.state[:8] + randomState()[8:]
			if other == l.state {
				t.Fatal("test bug: the states are the same")
			}
			before := r.issuer.tokenRequestCount()
			wantStatus(t, b.callback(t, other, code), http.StatusBadRequest)
			if after := r.issuer.tokenRequestCount(); after != before {
				t.Errorf("%d token requests reached the issuer, want none", after-before)
			}
		})
	})

	t.Run("a malformed state", func(t *testing.T) {
		b := r.browser()
		l := b.startLogin(t, "")
		code := r.issuer.authorize(t, l.authURL, person(newSubject(), nil))
		for _, c := range []struct{ name, state string }{
			{"empty", ""},
			{"shorter than 43 characters", l.state[:42]},
			{"not base64url", l.state[:42] + "."},
			{"markup", "<script>" + strings.Repeat("n", 35)},
		} {
			t.Run(c.name, func(t *testing.T) {
				before := r.issuer.tokenRequestCount()
				wantStatus(t, b.callback(t, c.state, code), http.StatusBadRequest)
				if after := r.issuer.tokenRequestCount(); after != before {
					t.Errorf("%d token requests reached the issuer, want none", after-before)
				}
				if health := r.browser().get(t, "/healthz"); health.status != http.StatusOK {
					t.Errorf("/healthz answered %d afterwards, want 200", health.status)
				}
			})
		}
	})

	t.Run("an altered verifier", func(t *testing.T) {
		b := r.browser()
		l := b.startLogin(t, "")
		b.setCookie(l.cookieName, l.tampered(t, "verifier", randomState()))
		code := r.issuer.authorize(t, l.authURL, person(newSubject(), nil))
		refusedBefore, sessionsBefore := r.issuer.refusals("pkce"), sessionCount(t, e.db)

		cb := b.callback(t, l.state, code)
		if got := r.issuer.refusals("pkce") - refusedBefore; got != 1 {
			t.Errorf("the issuer refused %d exchanges for their verifier, want 1", got)
		}
		if cb.status != http.StatusBadRequest {
			t.Errorf("the callback answered %d, want 400", cb.status)
		}
		if cb.sets(r.sessionCookieName()) {
			t.Error("the callback set a session cookie")
		}
		if after := sessionCount(t, e.db); after != sessionsBefore {
			t.Errorf("auth.session went from %d rows to %d", sessionsBefore, after)
		}
	})

	t.Run("a replayed callback", func(t *testing.T) {
		b := r.browser()
		s := b.signIn(t, "", person(newSubject(), nil))
		sessionsBefore, tokensBefore := sessionCount(t, e.db), r.issuer.tokenRequestCount()

		wantStatus(t, b.callback(t, s.login.state, s.code), http.StatusBadRequest)
		if after := sessionCount(t, e.db); after != sessionsBefore {
			t.Errorf("auth.session went from %d rows to %d", sessionsBefore, after)
		}
		if after := r.issuer.tokenRequestCount(); after != tokensBefore {
			t.Errorf("%d token requests reached the issuer, want none: the login cookie was not cleared", after-tokensBefore)
		}
	})

	t.Run("the issuer reports an error", func(t *testing.T) {
		const description = "Northwind housing officer cancelled the sign-in"
		b := r.browser()
		l := b.startLogin(t, "")
		cb := b.get(t, "/auth/callback?error=access_denied&error_description="+
			strings.ReplaceAll(description, " ", "+")+"&state="+l.state)
		wantStatus(t, cb, http.StatusBadRequest)
		for _, echo := range []string{"access_denied", description, "cancelled"} {
			if bytes.Contains(cb.body, []byte(echo)) {
				t.Errorf("the page echoes %q", echo)
			}
		}
		if !bytes.Equal(cb.body, failurePage(t).body) {
			t.Errorf("the page is not the static failure page:\n%s", cb.body)
		}
	})

	t.Run("one page for every failure", func(t *testing.T) {
		badState := failurePage(t)
		_, _, badToken := r.browser().attempt(t, person(newSubject(), map[string]any{"aud": "northwind-other-client"}))
		b := r.browser()
		issuerError := b.issuerError(t, b.startLogin(t, "").state)

		for name, resp := range map[string]response{
			"a bad state":     badState,
			"a bad token":     badToken,
			"an issuer error": issuerError,
		} {
			if resp.status != http.StatusBadRequest {
				t.Errorf("%s answered %d, want 400", name, resp.status)
			}
			if !linksHome.Match(resp.body) {
				t.Errorf("the page for %s does not link to /:\n%s", name, resp.body)
			}
			if !bytes.Equal(resp.body, badState.body) {
				t.Errorf("the page for %s differs from the page for a bad state:\n%s", name, resp.body)
			}
		}
	})

	t.Run("no caching or referrer", func(t *testing.T) {
		b := r.browser()
		l := b.startLogin(t, "")
		success := b.callback(t, l.state, r.issuer.authorize(t, l.authURL, person(newSubject(), nil)))
		wantStatus(t, success, http.StatusFound)
		failure := failurePage(t)
		signOut := b.post(t, "/auth/logout")
		signOutWithoutSession := r.browser().post(t, "/auth/logout")

		for name, resp := range map[string]response{
			"GET /auth/login":                     l.resp,
			"a callback that signs someone in":    success,
			"a callback that fails":               failure,
			"POST /auth/logout":                   signOut,
			"POST /auth/logout without a session": signOutWithoutSession,
		} {
			if !headerHas(resp.header, "Cache-Control", "no-store") {
				t.Errorf("%s: Cache-Control is %q, want no-store", name, resp.header.Values("Cache-Control"))
			}
			if got := resp.header.Get("Referrer-Policy"); got != "no-referrer" {
				t.Errorf("%s: Referrer-Policy is %q, want no-referrer", name, got)
			}
		}
	})
}
