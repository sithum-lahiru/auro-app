//go:build acceptance

package consolelogin

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// Requirement: The return target stays on this site.
func TestTheReturnTargetStaysOnThisSite(t *testing.T) {
	e := newEnv(t)
	r := e.start(t, setup{})

	t.Run("a pasted link", func(t *testing.T) {
		const pasted = "/decisions?status=denied&page=2"
		b := r.browser()
		shell := b.get(t, pasted)
		wantStatus(t, shell, http.StatusFound)
		next, err := url.Parse(shell.header.Get("Location"))
		if err != nil {
			t.Fatalf("the shell's Location is not a URL: %v", err)
		}
		l := r.parseLogin(t, b.get(t, next.RequestURI()))
		cb := b.callback(t, l.state, r.issuer.authorize(t, l.authURL, person(newSubject(), nil)))
		wantStatus(t, cb, http.StatusFound)
		if got := r.landing(cb); got != pasted {
			t.Errorf("landed on %q, want %q", got, pasted)
		}
	})

	t.Run("a crafted target", func(t *testing.T) {
		// Each value is return_to as the server reads it, after the query is decoded.
		for _, target := range []string{
			"https://evil.example",
			"//evil.example",
			`/\evil.example`,
			"/%09/evil.example",
			"/%2F%2Fevil.example",
			"/%5Cevil.example",
			"/decisions\r\nLocation: https://evil.example",
			"/decisions\nX-Northwind: injected",
			"/decisions\rX-Northwind: injected",
			"javascript:alert(1)",
			"/auth/",
			"/auth/login",
			"/auth/callback?state=northwind&code=northwind",
			"/auth/logout",
		} {
			t.Run(fmt.Sprintf("%q", target), func(t *testing.T) {
				s := r.browser().signIn(t, target, person(newSubject(), nil))
				if got := r.landing(s.callback); got != "/" {
					t.Errorf("return_to %q landed on %q, want /", target, got)
				}
			})
		}
	})

	t.Run("a target changed in the cookie", func(t *testing.T) {
		b := r.browser()
		l := b.startLogin(t, "/decisions")
		b.setCookie(l.cookieName, l.tampered(t, "return_to", "//evil.example"))
		cb := b.callback(t, l.state, r.issuer.authorize(t, l.authURL, person(newSubject(), nil)))
		wantStatus(t, cb, http.StatusFound)
		if got := r.landing(cb); got != "/" {
			t.Errorf("landed on %q, want /", got)
		}
	})
}
