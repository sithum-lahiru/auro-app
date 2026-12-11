//go:build acceptance

package personsignin

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// clientID is the registry's client at the fake issuer, as in the realm.
const clientID = "auro-registry"

// realmPath is where the fake issuer's identifier ends, as Keycloak's does.
const realmPath = "/realms/northwind"

var b64 = base64.RawURLEncoding

// tokenSpec is what the issuer puts in an ID token. Its claims are laid over the
// ones the issuer fills in: iss, aud, iat, exp and nonce.
type tokenSpec struct {
	claims map[string]any
}

// person is a good token for subject, with claims added. Nothing in a token
// says what its subject is registered as, so an agent's subject signs in with
// the same kind of token as a person's: that's design.md's misconfigured realm.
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

// fakeIssuer is an OIDC issuer on this machine, as AURO-71's design describes
// its own: discovery, a JWKS, a token endpoint that checks the client secret and
// the PKCE verifier, and an end-session endpoint. Tests play the person at its
// authorization endpoint through authorize, as a browser would.
type fakeIssuer struct {
	url    string
	secret string
	key    *rsa.PrivateKey
	kid    string

	mu        sync.Mutex
	grants    map[string]*grant
	exchanges map[string]bool // the codes the token endpoint gave tokens for
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	f := &fakeIssuer{
		secret:    "northwind-client-secret-" + randomString(18),
		key:       key,
		kid:       "northwind-" + randomString(6),
		grants:    map[string]*grant{},
		exchanges: map[string]bool{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+realmPath+"/.well-known/openid-configuration", f.serveDiscovery)
	mux.HandleFunc("GET "+realmPath+"/protocol/openid-connect/certs", f.serveKeys)
	mux.HandleFunc("POST "+realmPath+"/protocol/openid-connect/token", f.serveToken)
	mux.HandleFunc("GET "+realmPath+"/protocol/openid-connect/logout", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL + realmPath
	return f
}

func (f *fakeIssuer) endpoint(name string) string {
	return f.url + "/protocol/openid-connect/" + name
}

// endpointOf is a URL without its query, to compare with an endpoint.
func endpointOf(u *url.URL) string {
	return u.Scheme + "://" + u.Host + u.Path
}

// authorize plays the person at the issuer's authorization endpoint: it checks
// the URL the registry sent the browser to, and returns the code the issuer
// would send back to the callback.
func (f *fakeIssuer) authorize(t *testing.T, authURL *url.URL, spec tokenSpec) string {
	t.Helper()
	if got, want := endpointOf(authURL), f.endpoint("auth"); got != want {
		t.Fatalf("sign-in went to %s, want the issuer's authorization endpoint %s", got, want)
	}
	q := authURL.Query()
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

// exchanged reports whether the token endpoint gave tokens for code, so the
// registry had an ID token to check.
func (f *fakeIssuer) exchanged(code string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.exchanges[code]
}

func (f *fakeIssuer) serveDiscovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                f.url,
		"authorization_endpoint":                f.endpoint("auth"),
		"token_endpoint":                        f.endpoint("token"),
		"jwks_uri":                              f.endpoint("certs"),
		"end_session_endpoint":                  f.endpoint("logout"),
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"},
	})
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

// serveToken exchanges a code. It takes the client's credentials from the POST
// body, as AURO-71's design fixes, or from Basic auth.
func (f *fakeIssuer) serveToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	form := r.PostForm
	if form.Get("grant_type") != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	id, secret := form.Get("client_id"), form.Get("client_secret")
	if user, pass, ok := r.BasicAuth(); ok {
		id, _ = url.QueryUnescape(user)
		secret, _ = url.QueryUnescape(pass)
	}
	if id != clientID || secret != f.secret {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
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
	if g == nil || replayed || form.Get("redirect_uri") != g.redirectURI || s256(form.Get("code_verifier")) != g.challenge {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	idToken := f.idToken(g)
	f.mu.Lock()
	f.exchanges[code] = true
	f.mu.Unlock()
	// x/oauth2 refuses a token response with no access_token.
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": "northwind-access-" + randomString(24),
		"token_type":   "Bearer",
		"expires_in":   300,
		"id_token":     idToken,
	})
}

// idToken is an RS256 ID token for g, which lasts 5 minutes, as Keycloak's do.
func (f *fakeIssuer) idToken(g *grant) string {
	now := time.Now()
	claims := map[string]any{
		"iss":   f.url,
		"aud":   clientID,
		"iat":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
		"nonce": g.nonce,
	}
	maps.Copy(claims, g.spec.claims)
	input := segment(map[string]any{"typ": "JWT", "alg": "RS256", "kid": f.kid}) + "." + segment(claims)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return input + "." + b64.EncodeToString(sig)
}

func segment(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b64.EncodeToString(data)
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

// randomString is n random bytes as base64url without padding.
func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return b64.EncodeToString(b)
}

// randomHex is n random bytes as lower-case hex.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}

// randomState is a well-formed state: 32 random bytes, 43 characters.
func randomState() string {
	return randomString(32)
}

// newSubject is a subject no one has signed in with.
func newSubject() string {
	return "northwind-" + randomString(12)
}
