//go:build acceptance

package signout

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

// clientID is the registry's client at every issuer these tests run, as in the
// realm.
const clientID = "auro-registry"

// realmPath is where the fake issuer's identifier ends, as Keycloak's does.
const realmPath = "/realms/northwind"

var b64 = base64.RawURLEncoding

// tokenSpec is what the issuer puts in a person's ID token. Its claims are laid
// over the ones the issuer fills in: iss, aud, iat, exp and nonce.
type tokenSpec struct {
	claims map[string]any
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

// issued is what one code bought at the token endpoint.
type issued struct {
	idToken     string
	accessToken string
}

// fakeIssuer is an OIDC issuer on this machine, as AURO-71's design describes
// its own: discovery, a JWKS, a token endpoint that checks the client secret and
// the PKCE verifier, and, if asked for, an end-session endpoint. Tests play the
// person at its authorization endpoint through authorize, as a browser would.
type fakeIssuer struct {
	url        string
	secret     string
	key        *rsa.PrivateKey
	kid        string
	endSession bool

	mu          sync.Mutex
	grants      map[string]*grant
	issued      map[string]issued // by code
	stallTokens bool
}

func newFakeIssuer(t *testing.T, endSession bool) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	f := &fakeIssuer{
		secret:     "northwind-client-secret-" + randomString(18),
		key:        key,
		kid:        "northwind-" + randomString(6),
		endSession: endSession,
		grants:     map[string]*grant{},
		issued:     map[string]issued{},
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

func (f *fakeIssuer) serveDiscovery(w http.ResponseWriter, _ *http.Request) {
	doc := map[string]any{
		"issuer":                                f.url,
		"authorization_endpoint":                f.endpoint("auth"),
		"token_endpoint":                        f.endpoint("token"),
		"jwks_uri":                              f.endpoint("certs"),
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"},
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

// serveToken exchanges a code. It takes the client's credentials from the POST
// body, as AURO-71's design fixes, or from Basic auth.
func (f *fakeIssuer) serveToken(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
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
	tokens := issued{idToken: f.idToken(g), accessToken: "northwind-access-" + randomString(24)}
	f.mu.Lock()
	f.issued[code] = tokens
	f.mu.Unlock()
	// x/oauth2 refuses a token response with no access_token.
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": tokens.accessToken,
		"token_type":   "Bearer",
		"expires_in":   300,
		"id_token":     tokens.idToken,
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
	return f.sign(claims)
}

// sign is claims as a JWT signed RS256 with the key the issuer publishes.
func (f *fakeIssuer) sign(claims map[string]any) string {
	input := segment(map[string]any{"typ": "JWT", "alg": "RS256", "kid": f.kid}) + "." + segment(claims)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return input + "." + b64.EncodeToString(sig)
}

// tokensFor is the ID token and access token the issuer gave for code, if it
// gave any.
func (f *fakeIssuer) tokensFor(code string) (issued, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tokens, ok := f.issued[code]
	return tokens, ok
}

// mustTokens is tokensFor, and fails the test when the issuer gave none.
func (f *fakeIssuer) mustTokens(t *testing.T, code string) issued {
	t.Helper()
	tokens, ok := f.tokensFor(code)
	if !ok {
		t.Fatal("the issuer gave no tokens for the sign-in's code")
	}
	return tokens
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

// newHint is a logout hint no other sign-in carries, so a test can look for it
// anywhere.
func newHint() string {
	return "northwind-hint-" + randomHex(8)
}
