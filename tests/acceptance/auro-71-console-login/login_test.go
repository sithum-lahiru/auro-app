//go:build acceptance

package consolelogin

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Requirement: Sign-in starts with PKCE.
func TestSignInStartsWithPKCE(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	t.Run("starting a sign-in", func(t *testing.T) {
		b := r.browser()
		l := b.startLogin(t, "")

		if got, want := endpointOf(l.authURL), r.issuer.endpoint("auth"); got != want {
			t.Errorf("redirected to %s, want the issuer's authorization endpoint %s", got, want)
		}
		q := l.authURL.Query()
		for name, want := range map[string]string{
			"response_type":         "code",
			"code_challenge_method": "S256",
			"redirect_uri":          r.publicURL + "/auth/callback",
		} {
			if got := q.Get(name); got != want {
				t.Errorf("%s is %q, want %q", name, got, want)
			}
		}
		for _, name := range []string{"code_challenge", "state", "nonce"} {
			if q.Get(name) == "" {
				t.Errorf("the redirect has no %s", name)
			}
		}
		if got := s256(l.payload.verifier); got != q.Get("code_challenge") {
			t.Errorf("code_challenge %q is not the S256 of the cookie's verifier (%q)", q.Get("code_challenge"), got)
		}
		if !base64url43.MatchString(l.state) {
			t.Errorf("state %q is not 43 base64url characters", l.state)
		}

		c := l.setCookie
		if !c.HttpOnly {
			t.Error("the login cookie is not HttpOnly")
		}
		if c.SameSite != http.SameSiteLaxMode {
			t.Errorf("the login cookie's SameSite is %v, want Lax", c.SameSite)
		}
		if c.MaxAge != 600 {
			t.Errorf("the login cookie's Max-Age is %d, want 600", c.MaxAge)
		}
		if l.payload.state != l.state {
			t.Errorf("the login cookie's state %q differs from the URL's %q", l.payload.state, l.state)
		}
		if l.payload.nonce != l.nonce {
			t.Errorf("the login cookie's nonce %q differs from the URL's %q", l.payload.nonce, l.nonce)
		}

		again := b.startLogin(t, "")
		if again.state == l.state {
			t.Error("two sign-ins got the same state")
		}
		if again.nonce == l.nonce {
			t.Error("two sign-ins got the same nonce")
		}
	})

	t.Run("the login cookie on HTTPS", func(t *testing.T) {
		secure := e.start(t, setup{publicURL: "https://auro.northwind.test"})
		l := secure.browser().startLogin(t, "")
		if want := "__Host-auro_login_" + l.state[:8]; l.setCookie.Name != want {
			t.Errorf("the login cookie is named %s, want %s", l.setCookie.Name, want)
		}
		if !l.setCookie.Secure {
			t.Error("the login cookie is not Secure")
		}
		if l.setCookie.Path != "/" {
			t.Errorf("the login cookie's Path is %q, want /", l.setCookie.Path)
		}
	})

	t.Run("a forged Host header", func(t *testing.T) {
		resp := r.browser().do(t, http.MethodGet, "/auth/login", http.Header{"Host": {"evil.example"}})
		l := r.parseLogin(t, resp)
		if got, want := l.authURL.Query().Get("redirect_uri"), r.publicURL+"/auth/callback"; got != want {
			t.Errorf("redirect_uri is %q, want %q", got, want)
		}
	})

	t.Run("two logins at once", func(t *testing.T) {
		b := r.browser()
		first := b.startLogin(t, "/decisions")
		second := b.startLogin(t, "/approvals")
		if first.cookieName == second.cookieName {
			t.Fatalf("the two states share their first 8 characters, %q, which is a 1 in 2^48 chance: run again", first.state[:8])
		}
		if b.cookie(first.cookieName) != first.setCookie.Value {
			t.Fatal("the second sign-in overwrote the first one's login cookie")
		}

		subject := newSubject()
		firstCode := r.issuer.authorize(t, first.authURL, person(subject, nil))
		secondCode := r.issuer.authorize(t, second.authURL, person(subject, nil))

		cb := b.callback(t, first.state, firstCode)
		wantStatus(t, cb, http.StatusFound)
		if got := r.landing(cb); got != "/decisions" {
			t.Errorf("the first sign-in landed on %q, want /decisions", got)
		}
		if b.cookie(second.cookieName) != second.setCookie.Value {
			t.Fatal("completing the first sign-in overwrote or cleared the second one's login cookie")
		}

		cb = b.callback(t, second.state, secondCode)
		wantStatus(t, cb, http.StatusFound)
		if got := r.landing(cb); got != "/approvals" {
			t.Errorf("the second sign-in landed on %q, want /approvals", got)
		}
		if !cb.sets(r.sessionCookieName()) {
			t.Error("the second sign-in set no session cookie")
		}
	})

	t.Run("the issuer is down", func(t *testing.T) {
		down := e.start(t, setup{issuer: unreachableIssuer(t)})
		b := down.browser()
		if resp := b.get(t, "/auth/login"); resp.status != http.StatusServiceUnavailable {
			t.Errorf("/auth/login answered %d, want 503", resp.status)
		}
		if resp := b.get(t, "/healthz"); resp.status != http.StatusOK {
			t.Errorf("/healthz answered %d, want 200", resp.status)
		}
	})

	t.Run("the issuer stalls", func(t *testing.T) {
		stalled := e.start(t, setup{issuer: stallingIssuer(t)})
		resp := stalled.browser().get(t, "/auth/login")
		if resp.status != http.StatusServiceUnavailable {
			t.Errorf("/auth/login answered %d, want 503", resp.status)
		}
		if resp.elapsed > 10*time.Second {
			t.Errorf("/auth/login took %s, want under 10 s", resp.elapsed)
		}
	})

	t.Run("a long return target", func(t *testing.T) {
		long := "/decisions/" + strings.Repeat("n", 2100)
		l := r.browser().startLogin(t, long)
		if l.payload.returnTo != "/" {
			t.Errorf("the login cookie's return_to is %d bytes, want /", len(l.payload.returnTo))
		}
	})
}
