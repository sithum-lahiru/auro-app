//go:build acceptance

package consolelogin

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Requirement: Routes refuse what they should.
func TestRoutesRefuseWhatTheyShould(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})
	console := registryBuild(t)

	admin := r.browser()
	admin.signIn(t, "", person(newSubject(), map[string]any{"roles": []string{"admin"}}))
	noRoles := r.browser()
	noRoles.signIn(t, "", person(newSubject(), nil))

	t.Run("the API without a session", func(t *testing.T) {
		for _, path := range []string{"/api/me", "/api/anything"} {
			t.Run(path, func(t *testing.T) {
				wantProblem(t, r.browser().get(t, path), http.StatusUnauthorized)
			})
		}
	})

	t.Run("an unknown API path with a session", func(t *testing.T) {
		resp := admin.get(t, "/api/does-not-exist")
		if resp.status != http.StatusNotFound {
			t.Errorf("answered %d, want 404", resp.status)
		}
		if bytes.Equal(resp.body, console.shell) {
			t.Error("answered with index.html")
		}
	})

	t.Run("the API with no roles", func(t *testing.T) {
		wantProblem(t, noRoles.get(t, "/api/does-not-exist"), http.StatusForbidden)
	})

	t.Run("the shell with no roles", func(t *testing.T) {
		resp := noRoles.get(t, "/decisions")
		if resp.status != http.StatusOK {
			t.Fatalf("answered %d (Location %q), want 200 with the shell", resp.status, resp.header.Get("Location"))
		}
		if !bytes.Equal(resp.body, console.shell) {
			t.Errorf("the body is not the shell:\n%s", resp.body)
		}
	})

	t.Run("the shell without a session", func(t *testing.T) {
		resp := r.browser().get(t, "/decisions")
		wantStatus(t, resp, http.StatusFound)
		next, err := url.Parse(resp.header.Get("Location"))
		if err != nil {
			t.Fatalf("Location is not a URL: %v", err)
		}
		if next.IsAbs() && next.Scheme+"://"+next.Host != r.publicURL {
			t.Errorf("redirected off the console, to %s", next)
		}
		if next.Path != "/auth/login" || next.Query().Get("return_to") != "/decisions" {
			t.Errorf("redirected to %s, want /auth/login with return_to=/decisions", next)
		}
	})

	t.Run("built files", func(t *testing.T) {
		resp := r.browser().get(t, console.assetPath)
		wantStatus(t, resp, http.StatusOK)
		if !bytes.Equal(resp.body, console.asset) {
			t.Errorf("%s is not the built file", console.assetPath)
		}
	})

	t.Run("a missing asset", func(t *testing.T) {
		for _, c := range []struct {
			who string
			b   *browser
		}{
			{"with no session", r.browser()},
			{"with a session", admin},
		} {
			resp := c.b.get(t, "/assets/missing.js")
			if resp.status != http.StatusNotFound {
				t.Errorf("%s: answered %d, want 404", c.who, resp.status)
			}
			if bytes.Equal(resp.body, console.shell) {
				t.Errorf("%s: answered with index.html", c.who)
			}
		}
	})

	t.Run("no framing", func(t *testing.T) {
		shell := admin.get(t, "/decisions")
		wantStatus(t, shell, http.StatusOK)
		failed := r.browser().callback(t, randomState(), "northwind-code-unknown")
		wantStatus(t, failed, http.StatusBadRequest)

		for _, c := range []struct {
			what string
			resp response
		}{
			{"the shell", shell},
			{"a failed callback", failed},
		} {
			if got := c.resp.header.Get("X-Frame-Options"); !strings.EqualFold(got, "DENY") {
				t.Errorf("%s: X-Frame-Options is %q, want DENY", c.what, got)
			}
			csp := strings.TrimSuffix(strings.TrimSpace(c.resp.header.Get("Content-Security-Policy")), ";")
			if csp != "frame-ancestors 'none'" {
				t.Errorf("%s: Content-Security-Policy is %q, want frame-ancestors 'none'", c.what, csp)
			}
		}
	})

	t.Run("a write to the shell", func(t *testing.T) {
		if resp := admin.post(t, "/decisions"); resp.status != http.StatusMethodNotAllowed {
			t.Errorf("POST /decisions answered %d, want 405", resp.status)
		}
	})

	t.Run("health", func(t *testing.T) {
		if resp := r.browser().get(t, "/healthz"); resp.status != http.StatusOK {
			t.Errorf("/healthz answered %d, want 200", resp.status)
		}
	})

	t.Run("a cross-site write", func(t *testing.T) {
		b := r.browser()
		s := b.signIn(t, "", person(newSubject(), map[string]any{"roles": []string{"admin"}}))
		for _, path := range []string{"/auth/logout", "/api/me"} {
			resp := b.do(t, http.MethodPost, path, http.Header{
				"Sec-Fetch-Site": {"cross-site"},
				"Origin":         {"https://evil.example"},
			})
			if resp.status != http.StatusForbidden {
				t.Errorf("a cross-site POST to %s answered %d, want 403", path, resp.status)
			}
			if !sessionExists(t, e.db, s.cookie) {
				t.Fatalf("a cross-site POST to %s removed the session row", path)
			}
		}
	})
}
