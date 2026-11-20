package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// events are the logged lines whose msg is msg.
func (f *fixture) events(t *testing.T, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(f.logs.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("a log line isn't JSON: %q", line)
		}
		if e["msg"] == msg {
			out = append(out, e)
		}
	}
	return out
}

// startLogin is GET /auth/login, and the state it sent to the issuer.
func (b *browser) startLogin(t *testing.T, returnTo string) (*http.Response, string) {
	t.Helper()
	resp := b.get("/auth/login?" + url.Values{"return_to": {returnTo}}.Encode())
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("/auth/login answered %d", resp.StatusCode)
	}
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return resp, to.Query().Get("state")
}

func callback(state, code string) string {
	return "/auth/callback?" + url.Values{"state": {state}, "code": {code}}.Encode()
}

func cookie(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestSignIn(t *testing.T) {
	f := newFixture(t, publicURL)
	b := f.browser()
	login, state := b.startLogin(t, "/decisions?status=denied")
	wantPrivate(t, "/auth/login", login)
	lc := cookie(login, "auro_login_"+state[:8])
	if lc == nil || lc.MaxAge != 600 || !lc.HttpOnly || lc.SameSite != http.SameSiteLaxMode || lc.Secure || lc.Path != "/" {
		t.Fatalf("the login cookie is %+v", lc)
	}

	code := f.issuer.Approve(state)
	cb := b.get(callback(state, code))
	wantPrivate(t, "the callback", cb)
	if cb.StatusCode != http.StatusFound || cb.Header.Get("Location") != "/decisions?status=denied" {
		t.Fatalf("the callback answered %d to %q", cb.StatusCode, cb.Header.Get("Location"))
	}
	sc := cookie(cb, "auro_session")
	if sc == nil || sc.MaxAge != 0 || !sc.HttpOnly || sc.SameSite != http.SameSiteLaxMode || sc.Path != "/" {
		t.Fatalf("the session cookie is %+v", sc)
	}
	if c := cookie(cb, lc.Name); c == nil || c.MaxAge >= 0 {
		t.Errorf("the login cookie wasn't cleared: %+v", c)
	}

	if got := f.events(t, "auth.signed_in"); len(got) != 1 || got[0]["principal_id"] == "" {
		t.Errorf("auth.signed_in lines: %v", got)
	}
	for what, secret := range map[string]string{"state": state, "code": code, "login cookie": lc.Value, "session cookie": sc.Value, "name": "Maya Chen"} {
		if strings.Contains(f.logs.String(), secret) {
			t.Errorf("the log holds the %s", what)
		}
	}
}

func TestCookiesOnHTTPS(t *testing.T) {
	f := newFixture(t, "https://auro.northwind.test")
	b := f.browser()
	login, state := b.startLogin(t, "")
	if c := cookie(login, "__Host-auro_login_"+state[:8]); c == nil || !c.Secure {
		t.Errorf("the login cookie is %+v", c)
	}
	cb := b.get(callback(state, f.issuer.Approve(state)))
	if c := cookie(cb, "__Host-auro_session"); c == nil || !c.Secure || c.Path != "/" {
		t.Errorf("the session cookie is %+v", c)
	}
	if resp := b.get("/api/v1/me"); resp.StatusCode != http.StatusOK {
		t.Errorf("/api/v1/me answered %d with the __Host- cookie", resp.StatusCode)
	}
}

func TestCallbackRefusals(t *testing.T) {
	for _, c := range []struct {
		name, reason string
		run          func(t *testing.T, f *fixture, b *browser) *http.Response
	}{
		{"no login cookie", auth.ReasonBadState, func(t *testing.T, f *fixture, b *browser) *http.Response {
			_, state := f.browser().startLogin(t, "")
			return b.get(callback(state, f.issuer.Approve(state)))
		}},
		{"a malformed state", auth.ReasonBadState, func(t *testing.T, f *fixture, b *browser) *http.Response {
			return b.get(callback("<script>", "code"))
		}},
		{"the issuer's error=", auth.ReasonIssuerError, func(t *testing.T, f *fixture, b *browser) *http.Response {
			_, state := b.startLogin(t, "")
			return b.get(callback(state, f.issuer.Approve(state)) + "&error=access_denied")
		}},
		{"a refused exchange", auth.ReasonExchangeFailed, func(t *testing.T, f *fixture, b *browser) *http.Response {
			_, state := b.startLogin(t, "")
			f.issuer.ExchangeErr = identity.ErrExchange
			return b.get(callback(state, f.issuer.Approve(state)))
		}},
		{"a retired principal", auth.ReasonRetired, func(t *testing.T, f *fixture, b *browser) *http.Response {
			f.store.Retire(f.issuer.Claims.Subject)
			_, state := b.startLogin(t, "")
			return b.get(callback(state, f.issuer.Approve(state)))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, publicURL)
			b := f.browser()
			resp := c.run(t, f, b)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("answered %d, want 400", resp.StatusCode)
			}
			wantPrivate(t, "the failure page", resp)
			if resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Content-Security-Policy") != "frame-ancestors 'none'" {
				t.Errorf("the failure page can be framed: %v", resp.Header)
			}
			if !strings.Contains(body(t, resp), `<a href="/">`) {
				t.Error("the failure page doesn't link home")
			}
			if cookie(resp, "auro_session") != nil || f.store.Sessions() != 0 {
				t.Error("a refused callback made a session")
			}
			if len(b.cookies) != 0 {
				t.Errorf("the browser still holds %v", b.cookies)
			}
			if got := f.events(t, "auth.refused"); len(got) != 1 || got[0]["reason"] != c.reason {
				t.Errorf("auth.refused lines: %v, want one with reason %s", got, c.reason)
			}
		})
	}
}

func TestLoginWithTheIssuerDown(t *testing.T) {
	f := newFixture(t, publicURL)
	f.issuer.AuthCodeErr = identity.ErrUnreachable
	resp := f.browser().get("/auth/login")
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Location") != "" {
		t.Fatalf("answered %d to %q, want a 503", resp.StatusCode, resp.Header.Get("Location"))
	}
	wantPrivate(t, "the 503", resp)
	got := f.events(t, "auth.refused")
	if len(got) != 1 || got[0]["reason"] != auth.ReasonIssuerUnreachable || got[0]["issuer"] != "https://issuer.northwind.test" || got[0]["err"] == nil {
		t.Errorf("auth.refused lines: %v", got)
	}
}

func TestLogout(t *testing.T) {
	t.Run("signed in", func(t *testing.T) {
		f := newFixture(t, publicURL)
		b := f.browser()
		b.signIn(t)
		resp := b.post("/auth/logout")
		wantPrivate(t, "/auth/logout", resp)
		want := "https://issuer.northwind.test/logout?post_logout_redirect_uri=" + url.QueryEscape(publicURL+"/")
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != want {
			t.Errorf("answered %d to %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if f.store.Sessions() != 0 || len(b.cookies) != 0 {
			t.Errorf("%d sessions, cookies %v", f.store.Sessions(), b.cookies)
		}
		if got := f.events(t, "auth.signed_out"); len(got) != 1 || got[0]["id_token_hint"] != false || got[0]["logout_hint"] != false {
			t.Errorf("auth.signed_out lines: %v", got)
		}
	})
	t.Run("signed in, with hints", func(t *testing.T) {
		f := newFixture(t, publicURL)
		f.issuer.IDTokenHint = true
		f.issuer.Claims.LogoutHint = "northwind-hint-0001"
		b := f.browser()
		b.signIn(t)
		resp := b.post("/auth/logout")
		to, err := url.Parse(resp.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		if q := to.Query(); !strings.HasPrefix(q.Get("id_token_hint"), "token-for-") || q.Get("logout_hint") != "northwind-hint-0001" {
			t.Errorf("answered %d to %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		got := f.events(t, "auth.signed_out")
		if len(got) != 1 || got[0]["id_token_hint"] != true || got[0]["logout_hint"] != true {
			t.Errorf("auth.signed_out lines: %v", got)
		}
		if logs := f.logs.String(); strings.Contains(logs, "token-for-") || strings.Contains(logs, "northwind-hint-0001") {
			t.Error("a hint's value is in the log")
		}
	})
	t.Run("no session", func(t *testing.T) {
		resp := newFixture(t, publicURL).browser().post("/auth/logout")
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
			t.Errorf("answered %d to %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		wantPrivate(t, "/auth/logout", resp)
	})
	t.Run("the delete fails", func(t *testing.T) {
		f := newFixture(t, publicURL)
		b := f.browser()
		b.signIn(t)
		f.store.Fail(errors.New("connection refused"))
		if resp := b.post("/auth/logout"); resp.StatusCode != http.StatusServiceUnavailable || len(resp.Cookies()) != 0 {
			t.Errorf("answered %d, %v", resp.StatusCode, resp.Cookies())
		}
	})
	t.Run("cross-site, or a GET", func(t *testing.T) {
		f := newFixture(t, publicURL)
		b := f.browser()
		b.signIn(t)
		wantProblem(t, b.do(http.MethodPost, "/auth/logout", http.Header{"Sec-Fetch-Site": {"cross-site"}}), http.StatusForbidden)
		b.get("/auth/logout")
		if f.store.Sessions() != 1 {
			t.Error("the session is gone")
		}
	})
}
