package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

const publicURL = "http://127.0.0.1:8080"

var maya = identity.Claims{
	Issuer: "https://issuer.northwind.test", Subject: "0f4c2a91-maya", Name: "Maya Chen", HasName: true,
	Roles: []string{"approver"},
}

type fixture struct {
	store  *authtest.Store
	issuer *authtest.Issuer
	svc    *auth.Service
}

func newFixture() fixture {
	f := fixture{store: authtest.NewStore(), issuer: &authtest.Issuer{Claims: maya}}
	f.svc = auth.New(f.store, f.issuer, publicURL)
	return f
}

// signIn runs a whole sign-in and returns the session cookie's value.
func (f fixture) signIn(t *testing.T, returnTo string) auth.SignedIn {
	t.Helper()
	l, _, err := f.svc.Begin(context.Background(), returnTo)
	if err != nil {
		t.Fatal(err)
	}
	in, err := f.svc.Complete(context.Background(), l.Value(), l.State, f.issuer.Approve(l.State))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func reason(err error) string {
	var r *auth.Refusal
	if !errors.As(err, &r) {
		return fmt.Sprintf("not a Refusal: %v", err)
	}
	return r.Reason
}

func TestBegin(t *testing.T) {
	f := newFixture()
	l, redirect, err := f.svc.Begin(context.Background(), "/decisions?status=denied")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(redirect, "state="+l.State) {
		t.Errorf("the redirect %s doesn't carry the state", redirect)
	}
	if l.State == l.Nonce || l.Nonce == l.Verifier || !auth.ValidState(l.State) {
		t.Errorf("state, nonce and verifier aren't three fresh values: %+v", l)
	}
	if l.ReturnTo != "/decisions?status=denied" {
		t.Errorf("ReturnTo is %q", l.ReturnTo)
	}
	if l, _, _ := f.svc.Begin(context.Background(), "//evil.example"); l.ReturnTo != "/" {
		t.Errorf("a crafted target is kept as %q, want /", l.ReturnTo)
	}

	f.issuer.AuthCodeErr = fmt.Errorf("%w: connection refused", identity.ErrUnreachable)
	if _, _, err := f.svc.Begin(context.Background(), "/"); reason(err) != auth.ReasonIssuerUnreachable {
		t.Errorf("an unreachable issuer gives %s, want issuer_unreachable", reason(err))
	}
}

func TestComplete(t *testing.T) {
	f := newFixture()
	in := f.signIn(t, "/decisions?status=denied&page=2")
	if in.ReturnTo != "/decisions?status=denied&page=2" || in.PrincipalID.Version() != 7 {
		t.Errorf("signed in as %+v", in)
	}
	sum := sha256.Sum256([]byte(in.Cookie))
	row, ok := f.store.Stored(sum[:])
	if !ok {
		t.Fatal("no session is stored under the sha256 of the cookie")
	}
	if got := row.ExpiresAt.Sub(row.LastSeenAt); got != 8*time.Hour {
		t.Errorf("the session lasts %s, want 8h", got)
	}
	if again := f.signIn(t, "/"); again.PrincipalID != in.PrincipalID || again.Cookie == in.Cookie {
		t.Error("a second sign-in should reuse the principal with a new cookie")
	}
}

func TestCompleteRefusals(t *testing.T) {
	tamper := func(l auth.Login, name, value string) string {
		var m map[string]string
		data, _ := base64.RawURLEncoding.DecodeString(l.Value())
		_ = json.Unmarshal(data, &m)
		m[name] = value
		data, _ = json.Marshal(m)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	other := strings.Repeat("A", 43) // a well-formed state from no sign-in

	for _, c := range []struct {
		name, want string
		arrange    func(f fixture)
		callback   func(f fixture, l auth.Login, code string) (login, state, gotCode string)
	}{
		{"no login cookie", auth.ReasonBadState, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) { return "", l.State, code }},
		{"a malformed state", auth.ReasonBadState, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) {
				return l.Value(), l.State[:20], code
			}},
		{"another sign-in's state", auth.ReasonBadState, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) { return l.Value(), other, code }},
		{"the cookie's state changed", auth.ReasonBadState, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) {
				return tamper(l, "state", other), l.State, code
			}},
		{"a cookie that isn't a login", auth.ReasonBadState, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) { return "e30x", l.State, code }},
		{"a bad state and an issuer error", auth.ReasonBadState, nil,
			func(_ fixture, l auth.Login, _ string) (string, string, string) { return "", l.State, "" }},
		{"an issuer error", auth.ReasonIssuerError, nil,
			func(_ fixture, l auth.Login, _ string) (string, string, string) { return l.Value(), l.State, "" }},
		{"an altered verifier", auth.ReasonExchangeFailed, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) {
				return tamper(l, "verifier", other), l.State, code
			}},
		{"the token endpoint stalls", auth.ReasonIssuerUnreachable,
			func(f fixture) { f.issuer.ExchangeErr = fmt.Errorf("%w: deadline", identity.ErrUnreachable) }, nil},
		{"a bad token", auth.ReasonInvalidToken,
			func(f fixture) { f.issuer.VerifyErr = fmt.Errorf("%w: wrong aud", identity.ErrInvalidToken) }, nil},
		{"an altered nonce", auth.ReasonInvalidToken, nil,
			func(_ fixture, l auth.Login, code string) (string, string, string) {
				return tamper(l, "nonce", other), l.State, code
			}},
		{"a retired principal", auth.ReasonRetired, func(f fixture) { f.store.Retire(maya.Subject) }, nil},
		{"a principal that isn't a person", auth.ReasonNotAPerson, func(f fixture) { f.store.NotAPerson(maya.Subject) }, nil},
		{"the database fails", auth.ReasonDatabase, func(f fixture) { f.store.Fail(errors.New("permission denied")) }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			if c.arrange != nil {
				c.arrange(f)
			}
			l, _, err := f.svc.Begin(context.Background(), "/")
			if err != nil {
				t.Fatal(err)
			}
			login, state, code := l.Value(), l.State, f.issuer.Approve(l.State)
			if c.callback != nil {
				login, state, code = c.callback(f, l, code)
			}
			if _, err := f.svc.Complete(context.Background(), login, state, code); reason(err) != c.want {
				t.Errorf("refused for %s, want %s", reason(err), c.want)
			}
			if n := f.store.Sessions(); n != 0 {
				t.Errorf("%d sessions stored", n)
			}
		})
	}

	t.Run("a return target changed in the cookie", func(t *testing.T) {
		f := newFixture()
		l, _, _ := f.svc.Begin(context.Background(), "/decisions")
		in, err := f.svc.Complete(context.Background(), tamper(l, "return_to", "//evil.example"), l.State, f.issuer.Approve(l.State))
		if err != nil || in.ReturnTo != "/" {
			t.Errorf("Complete = %q, %v, want /", in.ReturnTo, err)
		}
	})
}

func TestResolve(t *testing.T) {
	ctx := context.Background()

	t.Run("a session", func(t *testing.T) {
		f := newFixture()
		in := f.signIn(t, "/")
		s, err := f.svc.Resolve(ctx, in.Cookie)
		if err != nil {
			t.Fatal(err)
		}
		if s.PrincipalID != in.PrincipalID || s.DisplayName != "Maya Chen" || len(s.Roles) != 1 || s.Roles[0] != "approver" {
			t.Errorf("Resolve = %+v", s)
		}
	})

	t.Run("no name falls back to the subject", func(t *testing.T) {
		f := newFixture()
		f.issuer.Claims.Name, f.issuer.Claims.HasName = "", false
		s, err := f.svc.Resolve(ctx, f.signIn(t, "/").Cookie)
		if err != nil || s.DisplayName != maya.Subject {
			t.Errorf("Resolve = %+v, %v, want the subject as the name", s, err)
		}
	})

	for _, c := range []struct {
		name   string
		cookie func(f fixture, cookie string) string
	}{
		{"no cookie", func(fixture, string) string { return "" }},
		{"a malformed cookie", func(_ fixture, c string) string { return c[:42] }},
		{"an unknown cookie", func(fixture, string) string { return strings.Repeat("A", 43) }},
		{"past the absolute expiry, though in use", func(f fixture, c string) string {
			for range 16 {
				f.store.Advance(30 * time.Minute)
				_, _ = f.svc.Resolve(ctx, c)
			}
			return c
		}},
		{"idle for over an hour", func(f fixture, c string) string { f.store.Advance(61 * time.Minute); return c }},
		{"retired mid-session", func(f fixture, c string) string { f.store.Retire(maya.Subject); return c }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			cookie := c.cookie(f, f.signIn(t, "/").Cookie)
			if _, err := f.svc.Resolve(ctx, cookie); !errors.Is(err, auth.ErrNoSession) {
				t.Errorf("Resolve: %v, want ErrNoSession", err)
			}
		})
	}

	t.Run("the database fails", func(t *testing.T) {
		f := newFixture()
		cookie := f.signIn(t, "/").Cookie
		f.store.Fail(errors.New("permission denied for table session"))
		if _, err := f.svc.Resolve(ctx, cookie); err == nil || errors.Is(err, auth.ErrNoSession) {
			t.Errorf("Resolve: %v, want the database's error, not ErrNoSession", err)
		}
	})

	t.Run("last seen is written at most once a minute", func(t *testing.T) {
		f := newFixture()
		cookie := f.signIn(t, "/").Cookie
		f.store.Advance(2 * time.Minute)
		for range 20 {
			if _, err := f.svc.Resolve(ctx, cookie); err != nil {
				t.Fatal(err)
			}
			f.store.Advance(2 * time.Second)
		}
		if n := f.store.Touches(); n != 1 {
			t.Errorf("last_seen_at was written %d times in 20 requests inside a minute, want 1", n)
		}
		f.store.Advance(59 * time.Minute)
		if _, err := f.svc.Resolve(ctx, cookie); err != nil {
			t.Errorf("a session last used 59 minutes ago: %v", err)
		}
	})
}

func TestEnd(t *testing.T) {
	ctx := context.Background()
	const endSession = "https://issuer.northwind.test/logout"

	for _, c := range []struct {
		name        string
		idTokenHint bool
		logoutHint  string
	}{
		{"no hints", false, ""},
		{"an ID token", true, ""},
		{"a logout hint", false, "northwind-hint-0001"},
		{"both", true, "northwind-hint-0001"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			f.issuer.EndSession = endSession
			f.issuer.IDTokenHint = c.idTokenHint
			f.issuer.Claims.LogoutHint = c.logoutHint
			cookie := f.signIn(t, "/").Cookie
			got, err := f.svc.End(ctx, cookie)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(got.URL, endSession+"?") {
				t.Fatalf("End = %s, want the end-session endpoint", got.URL)
			}
			u, err := url.Parse(got.URL)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if q.Get("post_logout_redirect_uri") != publicURL+"/" {
				t.Errorf("End = %s, want it back to %s/", got.URL, publicURL)
			}
			if sent := q.Has("id_token_hint"); sent != c.idTokenHint || got.IDTokenHint != sent {
				t.Errorf("id_token_hint sent %v, reported %v, want %v", sent, got.IDTokenHint, c.idTokenHint)
			}
			if c.idTokenHint && !strings.HasPrefix(q.Get("id_token_hint"), "token-for-") {
				t.Errorf("id_token_hint is %q, want the ID token from sign-in", q.Get("id_token_hint"))
			}
			if q.Get("logout_hint") != c.logoutHint || got.LogoutHint != (c.logoutHint != "") {
				t.Errorf("logout_hint is %q, reported %v, want %q", q.Get("logout_hint"), got.LogoutHint, c.logoutHint)
			}
			if _, err := f.svc.Resolve(ctx, cookie); !errors.Is(err, auth.ErrNoSession) {
				t.Errorf("the session survives sign-out: %v", err)
			}
		})
	}

	for _, c := range []struct {
		name    string
		arrange func(f fixture)
		cookie  func(cookie string) string
	}{
		{"no cookie", func(fixture) {}, func(string) string { return "" }},
		{"no end-session endpoint", func(f fixture) { f.issuer.EndSession = "" }, nil},
		{"the issuer doesn't answer", func(f fixture) { f.issuer.EndSessionErr = identity.ErrUnreachable }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			f.issuer.EndSession = endSession
			f.issuer.IDTokenHint = true
			f.issuer.Claims.LogoutHint = "northwind-hint-0001"
			cookie := f.signIn(t, "/").Cookie
			c.arrange(f)
			if c.cookie != nil {
				cookie = c.cookie(cookie)
			}
			if got, err := f.svc.End(ctx, cookie); got != (auth.Ended{URL: "/"}) || err != nil {
				t.Errorf("End = %+v, %v, want / with no hints", got, err)
			}
			if c.cookie == nil && f.store.Sessions() != 0 {
				t.Error("the session survives sign-out")
			}
		})
	}

	t.Run("the database fails", func(t *testing.T) {
		f := newFixture()
		cookie := f.signIn(t, "/").Cookie
		f.store.Fail(errors.New("permission denied"))
		if _, err := f.svc.End(ctx, cookie); err == nil {
			t.Error("End succeeded with the session still stored")
		}
	})
}
