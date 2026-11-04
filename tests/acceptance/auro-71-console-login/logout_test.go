//go:build acceptance

package consolelogin

import (
	"net/http"
	"net/url"
	"testing"
)

// Requirement: Sign-out ends both sessions.
func TestSignOutEndsBothSessions(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	t.Run("signing out", func(t *testing.T) {
		b := r.browser()
		s := b.signIn(t, "", person(newSubject(), nil))

		resp := b.post(t, "/auth/logout")
		wantStatus(t, resp, http.StatusSeeOther)
		next, err := url.Parse(resp.header.Get("Location"))
		if err != nil {
			t.Fatalf("Location is not a URL: %v", err)
		}
		if got, want := endpointOf(next), r.issuer.endpoint("logout"); got != want {
			t.Errorf("redirected to %s, want the issuer's end-session endpoint %s", got, want)
		}
		q := next.Query()
		if got := q.Get("client_id"); got != clientID {
			t.Errorf("client_id is %q, want %q", got, clientID)
		}
		if got, want := q.Get("post_logout_redirect_uri"), r.publicURL+"/"; got != want {
			t.Errorf("post_logout_redirect_uri is %q, want %q", got, want)
		}
		if sessionExists(t, e.db, s.cookie) {
			t.Error("the auth.session row is still there")
		}
		if !resp.clears(r.sessionCookieName()) {
			t.Errorf("the session cookie was not cleared; Set-Cookie: %q", resp.header.Values("Set-Cookie"))
		}

		old := r.browser()
		old.setCookie(r.sessionCookieName(), s.cookie)
		wantStatus(t, old.get(t, "/api/me"), http.StatusUnauthorized)
	})

	t.Run("signing out with no session", func(t *testing.T) {
		resp := r.browser().post(t, "/auth/logout")
		wantStatus(t, resp, http.StatusSeeOther)
		if got := r.landing(resp); got != "/" {
			t.Errorf("redirected to %q, want /", got)
		}
	})

	t.Run("an issuer with no end-session endpoint", func(t *testing.T) {
		bare := e.start(t, setup{issuer: newFakeIssuer(t, false)})
		b := bare.browser()
		s := b.signIn(t, "", person(newSubject(), nil))

		resp := b.post(t, "/auth/logout")
		wantStatus(t, resp, http.StatusSeeOther)
		if got := bare.landing(resp); got != "/" {
			t.Errorf("redirected to %q, want /", got)
		}
		if sessionExists(t, e.db, s.cookie) {
			t.Error("the auth.session row is still there")
		}
	})

	t.Run("logout is not a GET", func(t *testing.T) {
		b := r.browser()
		s := b.signIn(t, "", person(newSubject(), nil))
		b.get(t, "/auth/logout")
		if !sessionExists(t, e.db, s.cookie) {
			t.Error("GET /auth/logout deleted the session")
		}
	})
}
