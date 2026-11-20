package identity

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testClientID = "auro-registry"
	testRedirect = "http://127.0.0.1:8080/auth/callback"
	testKeyID    = "northwind-key-1"
)

var b64 = base64.RawURLEncoding

// fakeIssuer is a Keycloak-shaped issuer on httptest, signing with its own key.
type fakeIssuer struct {
	url string
	key *rsa.PrivateKey

	mu            sync.Mutex
	discoveries   int
	failDiscovery bool
	endSession    bool
	tokenStatus   int
	tokenBody     map[string]any
	stallToken    bool
	lastForm      url.Values
	lastAuth      string
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIssuer{key: key, endSession: true}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /realms/northwind/.well-known/openid-configuration", f.serveDiscovery)
	mux.HandleFunc("GET /realms/northwind/protocol/openid-connect/certs", f.serveKeys)
	mux.HandleFunc("POST /realms/northwind/protocol/openid-connect/token", f.serveToken)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL + "/realms/northwind"
	return f
}

func (f *fakeIssuer) issuer() *Issuer {
	return newIssuer(issuerConfig{
		url:      f.url,
		secret:   testSecret,
		clientID: testClientID,
		Scopes:   []string{"openid", "profile"},
		Claims:   claimNames{Subject: "sub", Name: "name", Roles: "roles", Groups: "groups"},
	}, testRedirect)
}

func (f *fakeIssuer) endpoint(name string) string { return f.url + "/protocol/openid-connect/" + name }

// seen is what the issuer has been asked so far.
func (f *fakeIssuer) seen() (discoveries int, form url.Values, auth string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.discoveries, f.lastForm, f.lastAuth
}

func (f *fakeIssuer) serveDiscovery(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discoveries++
	if f.failDiscovery {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	doc := map[string]any{
		"issuer":                 f.url,
		"authorization_endpoint": f.endpoint("auth"),
		"token_endpoint":         f.endpoint("token"),
		"jwks_uri":               f.endpoint("certs"),
		// Keycloak advertises HS256 too, so the verifier must pin RS256 itself.
		"id_token_signing_alg_values_supported": []string{"RS256", "HS256"},
	}
	if f.endSession {
		doc["end_session_endpoint"] = f.endpoint("logout")
	}
	_ = json.NewEncoder(w).Encode(doc)
}

func (f *fakeIssuer) serveKeys(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": testKeyID,
		"n": b64.EncodeToString(f.key.N.Bytes()),
		"e": b64.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
	}}})
}

func (f *fakeIssuer) serveToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	f.lastForm, f.lastAuth = r.PostForm, r.Header.Get("Authorization")
	status, body, stall := f.tokenStatus, f.tokenBody, f.stallToken
	f.mu.Unlock()
	if stall {
		<-r.Context().Done()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if status != 0 {
		w.WriteHeader(status)
	}
	_ = json.NewEncoder(w).Encode(body)
}

// claims are a good token's claims for nonce.
func (f *fakeIssuer) claims(nonce string) map[string]any {
	now := time.Now()
	return map[string]any{
		"iss": f.url, "aud": testClientID, "sub": "northwind-subject-1", "name": "Alex Rivera",
		"roles": []string{"approver", "offline_access"}, "groups": []string{"approver"},
		"nonce": nonce, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
}

// sign makes a JWT. key is an *rsa.PrivateKey for RS256, or []byte for HS256.
func sign(t *testing.T, alg string, key any, claims map[string]any) string {
	t.Helper()
	segment := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b64.EncodeToString(raw)
	}
	input := segment(map[string]any{"typ": "JWT", "alg": alg, "kid": testKeyID}) + "." + segment(claims)
	switch alg {
	case "RS256":
		sum := sha256.Sum256([]byte(input))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key.(*rsa.PrivateKey), crypto.SHA256, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		return input + "." + b64.EncodeToString(sig)
	case "HS256":
		mac := hmac.New(sha256.New, key.([]byte))
		mac.Write([]byte(input))
		return input + "." + b64.EncodeToString(mac.Sum(nil))
	}
	return input + "."
}

func TestDiscovery(t *testing.T) {
	t.Run("is lazy and retried", func(t *testing.T) {
		f := newFakeIssuer(t)
		f.failDiscovery = true
		i := f.issuer()
		if n, _, _ := f.seen(); n != 0 {
			t.Fatal("making the issuer called discovery")
		}
		if _, err := i.AuthCodeURL(t.Context(), "s", "n", "v"); !errors.Is(err, ErrUnreachable) {
			t.Fatalf("with discovery failing: %v, want ErrUnreachable", err)
		}
		f.mu.Lock()
		f.failDiscovery = false
		f.mu.Unlock()
		if _, err := i.AuthCodeURL(t.Context(), "s", "n", "v"); err != nil {
			t.Fatalf("once discovery works: %v", err)
		}
		_, err := i.AuthCodeURL(t.Context(), "s", "n", "v")
		if n, _, _ := f.seen(); err != nil || n != 2 {
			t.Errorf("a third call: %v, after %d discoveries, want 2", err, n)
		}
	})

	t.Run("a stalled issuer times out", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				t.Cleanup(func() { _ = conn.Close() })
			}
		}()
		i := newIssuer(issuerConfig{url: "http://" + ln.Addr().String() + "/realms/northwind", ClientID: testClientID}, testRedirect)
		i.timeout, i.client.Timeout = 200*time.Millisecond, 200*time.Millisecond
		start := time.Now()
		if _, err := i.AuthCodeURL(t.Context(), "s", "n", "v"); !errors.Is(err, ErrUnreachable) {
			t.Fatalf("AuthCodeURL: %v, want ErrUnreachable", err)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("it took %s", took)
		}
	})
}

func TestAuthCodeURL(t *testing.T) {
	f := newFakeIssuer(t)
	const verifier = "northwind-verifier-0123456789-0123456789-01234"
	raw, err := f.issuer().AuthCodeURL(t.Context(), "northwind-state", "northwind-nonce", verifier)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Scheme + "://" + u.Host + u.Path; got != f.endpoint("auth") {
		t.Errorf("it goes to %s, want %s", got, f.endpoint("auth"))
	}
	sum := sha256.Sum256([]byte(verifier))
	for name, want := range map[string]string{
		"response_type":         "code",
		"client_id":             testClientID,
		"redirect_uri":          testRedirect,
		"scope":                 "openid profile",
		"state":                 "northwind-state",
		"nonce":                 "northwind-nonce",
		"code_challenge":        b64.EncodeToString(sum[:]),
		"code_challenge_method": "S256",
	} {
		if got := u.Query().Get(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

func TestExchange(t *testing.T) {
	ok := map[string]any{"access_token": "northwind-access", "token_type": "Bearer", "id_token": "northwind.id.token"}

	t.Run("a good code", func(t *testing.T) {
		f := newFakeIssuer(t)
		f.tokenBody = ok
		got, err := f.issuer().Exchange(t.Context(), "northwind-code", "northwind-verifier")
		if err != nil {
			t.Fatal(err)
		}
		if got != "northwind.id.token" {
			t.Errorf("got %q, want the ID token", got)
		}
		_, form, auth := f.seen()
		for name, want := range map[string]string{
			"code": "northwind-code", "code_verifier": "northwind-verifier", "redirect_uri": testRedirect,
			"client_id": testClientID, "client_secret": testSecret,
		} {
			if got := form.Get(name); got != want {
				t.Errorf("the token request's %s is %q, want %q", name, got, want)
			}
		}
		if auth != "" {
			t.Error("the client authenticated in a header, want the POST body")
		}
	})

	t.Run("with an assertion", func(t *testing.T) {
		f := newFakeIssuer(t)
		f.tokenBody = ok
		i := f.issuer()
		i.secret, i.assertion = "", fixedSource{assertion: "northwind-assertion-0001"}
		if _, err := i.Exchange(t.Context(), "northwind-code", "northwind-verifier"); err != nil {
			t.Fatal(err)
		}
		_, form, auth := f.seen()
		for name, want := range map[string]string{
			"client_id": testClientID, "code": "northwind-code", "code_verifier": "northwind-verifier",
			"client_assertion_type": jwtBearer, "client_assertion": "northwind-assertion-0001",
		} {
			if got := form.Get(name); got != want {
				t.Errorf("the token request's %s is %q, want %q", name, got, want)
			}
		}
		if form.Has("client_secret") || auth != "" {
			t.Error("the token request carries a secret, want the assertion alone")
		}
	})

	t.Run("with an assertion whose source fails", func(t *testing.T) {
		f := newFakeIssuer(t)
		f.tokenBody = ok
		i := f.issuer()
		i.secret, i.assertion = "", fixedSource{err: errors.New("northwind metadata answered 404: northwind-body")}
		_, err := i.Exchange(t.Context(), "northwind-code", "northwind-verifier")
		if !errors.Is(err, ErrExchange) {
			t.Fatalf("Exchange: %v, want %v", err, ErrExchange)
		}
		if strings.Contains(err.Error(), "northwind-body") {
			t.Errorf("the error quotes the source's: %v", err)
		}
		if _, form, _ := f.seen(); form != nil {
			t.Error("the token endpoint was called after the source failed")
		}
	})

	for _, c := range []struct {
		name   string
		status int
		body   map[string]any
		stall  bool
		want   error
	}{
		{name: "a refused code", status: http.StatusBadRequest, body: map[string]any{"error": "invalid_grant"}, want: ErrExchange},
		{name: "a refused client", status: http.StatusUnauthorized, body: map[string]any{"error": "invalid_client"}, want: ErrExchange},
		{name: "no ID token", body: map[string]any{"access_token": "northwind-access", "token_type": "Bearer"}, want: ErrExchange},
		{name: "a stalled token endpoint", stall: true, want: ErrUnreachable},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeIssuer(t)
			f.tokenStatus, f.tokenBody, f.stallToken = c.status, c.body, c.stall
			i := f.issuer()
			i.timeout, i.client.Timeout = 300*time.Millisecond, 300*time.Millisecond
			if _, err := i.Exchange(t.Context(), "northwind-code", "northwind-verifier"); !errors.Is(err, c.want) {
				t.Errorf("Exchange: %v, want %v", err, c.want)
			}
		})
	}
}

func TestVerify(t *testing.T) {
	f := newFakeIssuer(t)
	i := f.issuer()
	const nonce = "northwind-nonce"

	t.Run("a good token", func(t *testing.T) {
		got, err := i.Verify(t.Context(), sign(t, "RS256", f.key, f.claims(nonce)), nonce)
		if err != nil {
			t.Fatal(err)
		}
		want := Claims{Issuer: f.url, Subject: "northwind-subject-1", Name: "Alex Rivera", HasName: true,
			Roles: []string{"approver"}, Groups: []string{"approver"}, HasGroups: true}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	})

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	with := func(name string, value any) map[string]any {
		c := f.claims(nonce)
		if value == nil {
			delete(c, name)
		} else {
			c[name] = value
		}
		return c
	}
	for _, c := range []struct {
		name  string
		token string
	}{
		{"signed by another key", sign(t, "RS256", other, f.claims(nonce))},
		{"alg none", sign(t, "none", nil, f.claims(nonce))},
		{"HS256 with the client secret", sign(t, "HS256", []byte(testSecret), f.claims(nonce))},
		{"the wrong iss", sign(t, "RS256", f.key, with("iss", "https://auth.northwind.test/realms/other"))},
		{"the wrong aud", sign(t, "RS256", f.key, with("aud", "another-client"))},
		{"a past exp", sign(t, "RS256", f.key, with("exp", time.Now().Add(-time.Minute).Unix()))},
		{"the wrong nonce", sign(t, "RS256", f.key, with("nonce", "another-nonce"))},
		{"no nonce", sign(t, "RS256", f.key, with("nonce", nil))},
		{"no subject", sign(t, "RS256", f.key, with("sub", nil))},
		{"not a JWT", "northwind-not-a-token"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := i.Verify(t.Context(), c.token, nonce); !errors.Is(err, ErrInvalidToken) {
				t.Errorf("Verify: %v, want ErrInvalidToken", err)
			}
		})
	}

	t.Run("no nonce to compare", func(t *testing.T) {
		if _, err := i.Verify(t.Context(), sign(t, "RS256", f.key, with("nonce", "")), ""); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("Verify with an empty nonce: %v, want ErrInvalidToken", err)
		}
	})
}

func TestEndSessionURL(t *testing.T) {
	const back = "http://127.0.0.1:8080/"
	for _, c := range []struct {
		name  string
		hints LogoutHints
		want  url.Values
	}{
		{"no hints", LogoutHints{}, url.Values{}},
		{"an ID token", LogoutHints{IDToken: "northwind-id-token"}, url.Values{"id_token_hint": {"northwind-id-token"}}},
		{"a logout hint", LogoutHints{LogoutHint: "northwind-hint-0001"}, url.Values{"logout_hint": {"northwind-hint-0001"}}},
		{"both", LogoutHints{IDToken: "northwind-id-token", LogoutHint: "northwind-hint-0001"},
			url.Values{"id_token_hint": {"northwind-id-token"}, "logout_hint": {"northwind-hint-0001"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeIssuer(t)
			raw, err := f.issuer().EndSessionURL(t.Context(), back, c.hints)
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := u.Scheme + "://" + u.Host + u.Path; got != f.endpoint("logout") {
				t.Errorf("it goes to %s, want %s", got, f.endpoint("logout"))
			}
			c.want.Set("client_id", testClientID)
			c.want.Set("post_logout_redirect_uri", back)
			if got := u.Query(); !reflect.DeepEqual(got, c.want) {
				t.Errorf("the query is %v, want %v", got, c.want)
			}
		})
	}

	t.Run("an issuer with none", func(t *testing.T) {
		f := newFakeIssuer(t)
		f.endSession = false
		hints := LogoutHints{IDToken: "northwind-id-token", LogoutHint: "northwind-hint-0001"}
		if got, err := f.issuer().EndSessionURL(t.Context(), back, hints); got != "" || err != nil {
			t.Errorf("got %q, %v, want no URL and no error", got, err)
		}
	})
}

func TestLogoutHints(t *testing.T) {
	c := Claims{Subject: "northwind-oid-1", LogoutHint: "northwind-hint-0001"}
	for _, idTokenHint := range []bool{false, true} {
		i := newIssuer(issuerConfig{IDTokenHint: idTokenHint}, testRedirect)
		want := LogoutHints{LogoutHint: "northwind-hint-0001"}
		if idTokenHint {
			want.IDToken = "northwind-id-token"
		}
		if got := i.LogoutHints("northwind-id-token", c); got != want {
			t.Errorf("with id_token_hint %v, got %+v, want %+v", idTokenHint, got, want)
		}
	}
}
