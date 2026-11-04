//go:build acceptance

package consolelogin

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// clientID is the registry's client at every issuer these tests run, as in the realm.
const clientID = "auro-registry"

// realmPath is where the fake issuer's identifier ends, as Keycloak's does.
const realmPath = "/realms/northwind"

var b64 = base64.RawURLEncoding

// absentClaim, as a claim's value, removes that claim from the ID token.
type absentClaim struct{}

var absent = absentClaim{}

// signing is how the fake issuer signs an ID token.
type signing int

const (
	signedRS256       signing = iota // with the key it publishes: a good token
	signedByOtherKey                 // RS256 with a key it never published, under the published kid
	signedNone                       // alg: none, and no signature
	signedHS256Secret                // HS256, keyed with the client secret
)

// tokenSpec is what the issuer puts in a person's ID token. Its claims are laid
// over the ones the issuer fills in, iss, aud, iat, exp and nonce, and absent
// removes one.
type tokenSpec struct {
	claims  map[string]any
	signing signing
}

// person is a good token for subject, with claims added.
func person(subject string, claims map[string]any) tokenSpec {
	all := map[string]any{"sub": subject}
	maps.Copy(all, claims)
	return tokenSpec{claims: all}
}

// grant is one authorization the issuer has given, waiting for its code.
type grant struct {
	challenge   string
	redirectURI string
	nonce       string
	spec        tokenSpec
	used        bool
}

// fakeIssuer is an OIDC issuer on this machine: discovery, a JWKS, a token endpoint
// that checks the client secret and the PKCE verifier, and, if asked for, an
// end-session endpoint. Tests play the person at its authorization endpoint
// through authorize, as a browser would.
type fakeIssuer struct {
	url        string
	secret     string
	key        *rsa.PrivateKey
	otherKey   *rsa.PrivateKey
	kid        string
	endSession bool

	mu            sync.Mutex
	grants        map[string]*grant
	tokenRequests int
	refused       map[string]int
	issued        map[string][]string // code → the ID token and access token it bought
	stallTokens   bool
}

func newFakeIssuer(t *testing.T, endSession bool) *fakeIssuer {
	t.Helper()
	f := &fakeIssuer{
		secret:     "northwind-client-secret-" + randomString(18),
		key:        newRSAKey(t),
		otherKey:   newRSAKey(t),
		kid:        "northwind-" + randomString(6),
		endSession: endSession,
		grants:     map[string]*grant{},
		refused:    map[string]int{},
		issued:     map[string][]string{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+realmPath+"/.well-known/openid-configuration", f.serveDiscovery)
	mux.HandleFunc("GET "+realmPath+"/protocol/openid-connect/certs", f.serveKeys)
	mux.HandleFunc("POST "+realmPath+"/protocol/openid-connect/token", f.serveToken)
	if endSession {
		mux.HandleFunc("GET "+realmPath+"/protocol/openid-connect/logout", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL + realmPath
	return f
}

// unreachableIssuer is an issuer URL on a port nothing listens on.
func unreachableIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	return &fakeIssuer{
		url:    fmt.Sprintf("http://127.0.0.1:%d%s", freePort(t), realmPath),
		secret: "northwind-client-secret-" + randomString(18),
	}
}

// stallingIssuer accepts connections and never answers on them.
func stallingIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var mu sync.Mutex
	var held []net.Conn
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range held {
			_ = conn.Close()
		}
	})
	return &fakeIssuer{
		url:    "http://" + ln.Addr().String() + realmPath,
		secret: "northwind-client-secret-" + randomString(18),
	}
}

func (f *fakeIssuer) endpoint(name string) string {
	return f.url + "/protocol/openid-connect/" + name
}

// endpointOf is a URL without its query, to compare with an endpoint.
func endpointOf(u *url.URL) string {
	return u.Scheme + "://" + u.Host + u.Path
}

// authorize plays the person at the issuer's authorization endpoint: it checks the
// URL the registry sent the browser to, and returns the code the issuer would send
// back to the callback.
func (f *fakeIssuer) authorize(t *testing.T, authURL *url.URL, spec tokenSpec) string {
	t.Helper()
	if got, want := endpointOf(authURL), f.endpoint("auth"); got != want {
		t.Fatalf("sign-in went to %s, want the issuer's authorization endpoint %s", got, want)
	}
	q := authURL.Query()
	for name, want := range map[string]string{
		"response_type":         "code",
		"client_id":             clientID,
		"code_challenge_method": "S256",
	} {
		if got := q.Get(name); got != want {
			t.Fatalf("the authorization URL has %s=%q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"state", "nonce", "code_challenge", "redirect_uri"} {
		if q.Get(name) == "" {
			t.Fatalf("the authorization URL has no %s: %s", name, authURL)
		}
	}
	code := "northwind-code-" + randomString(24)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.grants[code] = &grant{
		challenge:   q.Get("code_challenge"),
		redirectURI: q.Get("redirect_uri"),
		nonce:       q.Get("nonce"),
		spec:        spec,
	}
	return code
}

func (f *fakeIssuer) serveDiscovery(w http.ResponseWriter, _ *http.Request) {
	doc := map[string]any{
		"issuer":                   f.url,
		"authorization_endpoint":   f.endpoint("auth"),
		"token_endpoint":           f.endpoint("token"),
		"jwks_uri":                 f.endpoint("certs"),
		"response_types_supported": []string{"code"},
		"subject_types_supported":  []string{"public"},
		// Keycloak advertises HS256 too, so the registry has to pin RS256 itself.
		"id_token_signing_alg_values_supported": []string{"RS256", "HS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post"},
	}
	if f.endSession {
		doc["end_session_endpoint"] = f.endpoint("logout")
	}
	writeJSON(w, http.StatusOK, doc)
}

func (f *fakeIssuer) serveKeys(w http.ResponseWriter, _ *http.Request) {
	pub := f.key.PublicKey
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]any{{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": f.kid,
		"n":   b64.EncodeToString(pub.N.Bytes()),
		"e":   b64.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// serveToken exchanges a code. The client authenticates in the POST body, as
// design.md fixes (AuthStyleInParams).
func (f *fakeIssuer) serveToken(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.tokenRequests++
	stall := f.stallTokens
	f.mu.Unlock()
	if stall {
		select {
		case <-r.Context().Done():
		case <-time.After(15 * time.Second):
		}
		return
	}
	if err := r.ParseForm(); err != nil {
		f.refuse(w, "form", "invalid_request")
		return
	}
	form := r.PostForm
	if form.Get("grant_type") != "authorization_code" {
		f.refuse(w, "grant_type", "unsupported_grant_type")
		return
	}
	if form.Get("client_id") != clientID || form.Get("client_secret") != f.secret {
		f.refuse(w, "client", "invalid_client")
		return
	}
	code := form.Get("code")
	f.mu.Lock()
	g := f.grants[code]
	replayed := g != nil && g.used
	if g != nil {
		g.used = true
	}
	f.mu.Unlock()
	if g == nil || replayed {
		f.refuse(w, "code", "invalid_grant")
		return
	}
	if form.Get("redirect_uri") != g.redirectURI {
		f.refuse(w, "redirect_uri", "invalid_grant")
		return
	}
	if s256(form.Get("code_verifier")) != g.challenge {
		f.refuse(w, "pkce", "invalid_grant")
		return
	}
	idToken := f.idToken(g)
	access := "northwind-access-" + randomString(24)
	f.mu.Lock()
	f.issued[code] = []string{idToken, access}
	f.mu.Unlock()
	// x/oauth2 refuses a token response with no access_token.
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   300,
		"id_token":     idToken,
	})
}

func (f *fakeIssuer) refuse(w http.ResponseWriter, why, code string) {
	f.mu.Lock()
	f.refused[why]++
	f.mu.Unlock()
	status := http.StatusBadRequest
	if code == "invalid_client" {
		status = http.StatusUnauthorized
	}
	writeJSON(w, status, map[string]string{"error": code})
}

func (f *fakeIssuer) idToken(g *grant) string {
	now := time.Now()
	claims := map[string]any{
		"iss":   f.url,
		"aud":   clientID,
		"iat":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
		"nonce": g.nonce,
	}
	for name, value := range g.spec.claims {
		if _, gone := value.(absentClaim); gone {
			delete(claims, name)
			continue
		}
		claims[name] = value
	}
	return f.sign(claims, g.spec.signing)
}

func (f *fakeIssuer) sign(claims map[string]any, how signing) string {
	header := map[string]any{"typ": "JWT", "alg": "RS256", "kid": f.kid}
	switch how {
	case signedNone:
		header = map[string]any{"typ": "JWT", "alg": "none"}
	case signedHS256Secret:
		header["alg"] = "HS256"
	}
	input := segment(header) + "." + segment(claims)
	var sig []byte
	switch how {
	case signedRS256:
		sig = rsaSign(f.key, input)
	case signedByOtherKey:
		sig = rsaSign(f.otherKey, input)
	case signedHS256Secret:
		mac := hmac.New(sha256.New, []byte(f.secret))
		mac.Write([]byte(input))
		sig = mac.Sum(nil)
	case signedNone:
	}
	return input + "." + b64.EncodeToString(sig)
}

// tokenRequestCount is how many requests have reached the token endpoint.
func (f *fakeIssuer) tokenRequestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenRequests
}

// refusals is how many token requests the issuer refused for why, such as "pkce".
func (f *fakeIssuer) refusals(why string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refused[why]
}

// tokensFor is the ID token and access token the issuer gave for code, if any.
func (f *fakeIssuer) tokensFor(code string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.issued[code]...)
}

// stall makes the token endpoint accept requests and never answer them.
func (f *fakeIssuer) stall(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stallTokens = on
}

func segment(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b64.EncodeToString(data)
}

func rsaSign(key *rsa.PrivateKey, input string) []byte {
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return sig
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// s256 is a PKCE challenge for verifier.
func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return b64.EncodeToString(sum[:])
}

func newRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	return key
}

// randomString is n random bytes as base64url without padding.
func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return b64.EncodeToString(b)
}

// randomState is a well-formed state: 32 random bytes, 43 characters.
func randomState() string {
	return randomString(32)
}

// newSubject is a subject no one has signed in with.
func newSubject() string {
	return "northwind-" + randomString(12)
}
