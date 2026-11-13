//go:build acceptance

// Package exchange holds the locked acceptance tests of AURO-119 for the code
// exchange, written from the plan before any code exists (ADR-007, ADR-008).
// design.md's test strategy puts them at package level, because the registry
// binary's azure_vm source always asks 169.254.169.254, which answers or not
// depending on the machine running the test. So they build the registry's
// sign-in from an issuer file, as cmd/registry does, with a fake source named
// azure_vm in place of the VM's identity:
//
//   - identity.Load, then Config.Check with identity.Sources, then the login
//     issuer: a real identity.Issuer, holding the fake source
//   - auth.New(auth.NewPostgres(pool), issuer, publicURL) against a dbtest
//     database seeded under the fake issuer, as AURO-71's harness sets it up,
//     with pool logged in as a member of auro_registry, as the binary is
//   - api.NewHandler on that service, as AURO-85's locked tests build it, so a
//     test reaches the callback over HTTP and sees its real page and cookies
//
// The issuer is their own fake, an httptest server that signs RS256 ID tokens and
// records the body of every token request. Everything the registry logs goes to
// one buffer as JSON lines, every level included, as its stdout would hold them.
// They use only the names this change's design.md gives, AURO-71's design and
// deviations give, and AURO-85's locked harness uses, and loginIssuer says why it
// calls one of them by name.
//
// The one Test is the requirement "A deployed console signs in with an assertion,
// not a secret" of specs/console-login/spec.md, and each subtest is one of its
// scenarios, by name.
package exchange

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// publicURL is the console's origin, as AURO-85's tests have it, so the session
// cookie is auro_session.
const publicURL = "http://127.0.0.1:8080"

// sessionCookie is the session cookie's name under publicURL.
const sessionCookie = "auro_session"

// The env names in design.md's issuers.entra.yaml, and fictional values for them.
// The client ID comes from the env, as UAT's does, so every sign-in here also
// uses the expanded client_id in the authorize URL, the token request and the ID
// token's audience check, as design.md's rules say.
const (
	clientIDEnv      = "ENTRA_CONSOLE_CLIENT_ID"
	consoleClientID  = "00000000-0000-4000-8000-00000000a119"
	identityEnv      = "AURO_CONSOLE_IDENTITY_CLIENT_ID"
	identityClientID = "00000000-0000-4000-8000-0000000000c1"
)

// jwtBearer is RFC 7523's client_assertion_type.
const jwtBearer = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

// tenantPath is where the fake issuer's identifier ends, as Entra's does.
const tenantPath = "/northwind-tenant/v2.0"

var b64 = base64.RawURLEncoding

// issuerFile is design.md's issuers.entra.yaml, with the fake issuer's URL in
// place of Entra's.
func issuerFile(issuerURL string) string {
	return fmt.Sprintf(`login: entra
issuers:
  entra:
    url: %s
    client_id: ${%s}
    scopes: [openid, profile]
    credential: { kind: assertion, source: azure_vm, env: %s }
    claims: { subject: oid, name: name, roles: roles, groups: roles }
`, issuerURL, clientIDEnv, identityEnv)
}

// env is one migrated database, seeded under one fake issuer, with a pool logged
// in as the registry is.
type env struct {
	db     *dbtest.DB
	pool   *pgxpool.Pool
	issuer *fakeIssuer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	iss := newFakeIssuer(t)
	d := dbtest.New(t)
	setSeedIssuer(t, d, iss.url)
	d.Seed(t)

	// A name of its own, so no other test's login can clash with it.
	role := "auro_registry_login_" + randomHex(6)
	password := randomString(24)
	mustExec(t, d, "CREATE ROLE "+role+" LOGIN PASSWORD '"+password+"' IN ROLE auro_registry")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(role, password)
	pool, err := pgxpool.New(context.Background(), u.String())
	if err != nil {
		t.Fatalf("connect as %s: %v", role, err)
	}
	t.Cleanup(pool.Close)
	return &env{db: d, pool: pool, issuer: iss}
}

// registry is the registry's sign-in, built as cmd/registry builds it, with
// everything it logs in log.
type registry struct {
	e       *env
	handler http.Handler
	log     *lockedBuffer
}

// newRegistry builds the registry's sign-in from issuerFile, with src as the
// azure_vm source. When logged is true, src is wrapped in identity.Logged with
// the registry's logger, as cmd/registry wraps the VM's identity.
func (e *env) newRegistry(t *testing.T, src identity.AssertionSource, logged bool) *registry {
	t.Helper()
	log, logger := newLog()
	r := &registry{e: e, log: log}

	cfg, err := identity.Load(writeFile(t, issuerFile(e.issuer.url)))
	if err != nil {
		t.Fatalf("identity.Load refused UAT's issuer file: %v", err)
	}
	vars := map[string]string{clientIDEnv: consoleClientID, identityEnv: identityClientID}
	var mu sync.Mutex
	var given []string
	sources := identity.Sources{
		"azure_vm": func(id string) identity.AssertionSource {
			mu.Lock()
			given = append(given, id)
			mu.Unlock()
			if logged {
				return identity.Logged("azure_vm", src, logger)
			}
			return src
		},
	}
	if err := cfg.Check(func(name string) string { return vars[name] }, sources); err != nil {
		t.Fatalf("Check refused a complete configuration: %v", err)
	}
	iss := loginIssuer(t, &cfg, publicURL+"/auth/callback")

	// design.md: each source takes the value of the credential's env var.
	mu.Lock()
	for _, id := range given {
		if id != identityClientID {
			t.Errorf("the azure_vm source was built with %q, want %s's value %q", id, identityEnv, identityClientID)
		}
	}
	mu.Unlock()

	svc := auth.New(auth.NewPostgres(e.pool), iss, publicURL)
	r.handler = api.NewHandler(api.Config{PublicURL: publicURL, IssuerURL: e.issuer.url, Logger: logger}, svc, &api.Server{})
	return r
}

// loginIssuer is the login issuer of a checked configuration, as cmd/registry
// builds it. AURO-71's deviations.md names Config.LoginIssuer(redirectURL) as
// what builds it after Check, but gives neither its parameter's type nor its
// results, and this change's plan doesn't either. So it is called by name, with
// the redirect URL as a string, and may return the issuer alone or with an error.
func loginIssuer(t *testing.T, cfg any, redirectURL string) auth.Issuer {
	t.Helper()
	v := reflect.ValueOf(cfg)
	m := v.MethodByName("LoginIssuer")
	for !m.IsValid() && v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
		m = v.MethodByName("LoginIssuer")
	}
	if !m.IsValid() {
		t.Fatalf("%T has no LoginIssuer method, which AURO-71's deviations.md says builds the login issuer", cfg)
	}
	mt := m.Type()
	if mt.NumIn() != 1 || mt.In(0).Kind() != reflect.String || mt.NumOut() < 1 || mt.NumOut() > 2 {
		t.Fatalf("LoginIssuer is %s; these tests call it with the redirect URL as a string", mt)
	}
	out := m.Call([]reflect.Value{reflect.ValueOf(redirectURL).Convert(mt.In(0))})
	if len(out) == 2 {
		if err, _ := out[1].Interface().(error); err != nil {
			t.Fatalf("build the login issuer: %v", err)
		}
	}
	iss, ok := out[0].Interface().(auth.Issuer)
	if !ok {
		t.Fatalf("LoginIssuer returns %s, which does not meet auth.Issuer", mt.Out(0))
	}
	return iss
}

// fakeSource is an assertion source whose answers a test chooses. answer gets the
// call's number, from 1.
type fakeSource struct {
	answer func(ctx context.Context, n int) (string, error)

	mu    sync.Mutex
	calls int
}

func (s *fakeSource) Assertion(ctx context.Context) (string, error) {
	s.mu.Lock()
	s.calls++
	n := s.calls
	s.mu.Unlock()
	return s.answer(ctx, n)
}

// count is how many times the source has been asked.
func (s *fakeSource) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// answering is a source that returns assertion every time.
func answering(assertion string) *fakeSource {
	return &fakeSource{answer: func(context.Context, int) (string, error) { return assertion, nil }}
}

// numbered is a source whose nth answer is prefix, a hyphen, and n in four digits.
func numbered(prefix string) *fakeSource {
	return &fakeSource{answer: func(_ context.Context, n int) (string, error) {
		return fmt.Sprintf("%s-%04d", prefix, n), nil
	}}
}

// failing is a source that fails every time with err, and returns assertion beside
// it, so a test can see that the value is never used or logged.
func failing(assertion string, err error) *fakeSource {
	return &fakeSource{answer: func(context.Context, int) (string, error) { return assertion, err }}
}

// stalling is a source that answers only when its context ends, or after 15 s if
// the context has no deadline.
func stalling() *fakeSource {
	return &fakeSource{answer: func(ctx context.Context, _ int) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(15 * time.Second):
			return "", fmt.Errorf("northwind: no answer in 15 s")
		}
	}}
}

// statusError is a failure that carries an HTTP status, as design.md says an
// error does, with a response body in its text, as a careless source's might.
type statusError struct {
	status int
	body   string
}

func (e statusError) Error() string {
	return fmt.Sprintf("northwind metadata service answered %d: %s", e.status, e.body)
}

func (e statusError) HTTPStatus() int { return e.status }

// response is what the handler answered.
type response struct {
	status  int
	header  http.Header
	body    []byte
	cookies []*http.Cookie
}

// sets reports whether the response sets name to a live value.
func (resp response) sets(name string) bool {
	for _, c := range resp.cookies {
		if c.Name == name && c.Value != "" && !cleared(c) {
			return true
		}
	}
	return false
}

func cleared(c *http.Cookie) bool {
	return c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now()))
}

// browser keeps cookies by name, as a browser would for the console's origin.
type browser struct {
	r       *registry
	cookies map[string]string
}

func (r *registry) browser() *browser {
	return &browser{r: r, cookies: map[string]string{}}
}

// get sends one GET through the handler with the browser's cookies, and keeps the
// cookies the answer sets.
func (b *browser) get(t *testing.T, path string) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, publicURL+path, nil)
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	b.r.handler.ServeHTTP(rec, req)
	res := rec.Result()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read the answer to GET %s: %v", path, err)
	}
	out := response{status: res.StatusCode, header: res.Header, body: body, cookies: res.Cookies()}
	for _, c := range out.cookies {
		if cleared(c) {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	return out
}

// login is where /auth/login sent the browser.
type login struct {
	authURL *url.URL
	state   string
}

func (b *browser) startLogin(t *testing.T) login {
	t.Helper()
	resp := b.get(t, "/auth/login")
	if resp.status != http.StatusFound {
		t.Fatalf("/auth/login answered %d, want 302:\n%s\nlog:\n%s", resp.status, resp.body, b.r.log.String())
	}
	authURL, err := url.Parse(resp.header.Get("Location"))
	if err != nil {
		t.Fatalf("/auth/login's Location is not a URL: %v", err)
	}
	return login{authURL: authURL, state: authURL.Query().Get("state")}
}

func (b *browser) callback(t *testing.T, state, code string) response {
	t.Helper()
	return b.get(t, "/auth/callback?"+url.Values{"state": {state}, "code": {code}}.Encode())
}

// attempt runs a whole sign-in as a new person, and returns the login, the code
// the issuer gave, and the callback's answer, whatever it is.
func (b *browser) attempt(t *testing.T) (login, string, response) {
	t.Helper()
	l := b.startLogin(t)
	code := b.r.e.issuer.authorize(t, l.authURL, newSubject())
	return l, code, b.callback(t, l.state, code)
}

// signIn runs a whole sign-in as a new person, wants it to succeed, and returns
// the code the issuer gave.
func (b *browser) signIn(t *testing.T) string {
	t.Helper()
	_, code, cb := b.attempt(t)
	if cb.status != http.StatusFound || !cb.sets(sessionCookie) {
		t.Fatalf("the callback answered %d and set %q, want 302 and a session cookie:\n%s\nlog:\n%s",
			cb.status, cb.header.Values("Set-Cookie"), cb.body, b.r.log.String())
	}
	return code
}

// failurePage is what a callback whose state matches no login cookie gets:
// AURO-71's one page for every failure.
func (r *registry) failurePage(t *testing.T) response {
	t.Helper()
	resp := r.browser().callback(t, randomString(32), "northwind-code-unknown")
	if resp.status != http.StatusBadRequest {
		t.Fatalf("a callback with an unknown state answered %d, want 400:\n%s", resp.status, resp.body)
	}
	return resp
}

// grant is one authorization the issuer has given, waiting for its code.
type grant struct {
	challenge   string
	redirectURI string
	nonce       string
	subject     string
	used        bool
}

// tokenRequest is one request to the token endpoint, as the issuer received it.
type tokenRequest struct {
	form          url.Values
	authorization string
}

// fakeIssuer is an OIDC issuer on this machine: discovery, a key set, and a token
// endpoint that records every request, checks the code and the PKCE verifier, and
// accepts only a client that sends its client_id and an RFC 7523 assertion in the
// body and no secret anywhere, as Entra does for an app with a federated
// credential. Tests play the person at its authorization endpoint through
// authorize, as a browser would.
type fakeIssuer struct {
	url string
	key *rsa.PrivateKey
	kid string

	mu       sync.Mutex
	grants   map[string]*grant
	requests []tokenRequest
	issued   map[string][]string // code → the ID token and access token it bought
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	f := &fakeIssuer{
		key:    key,
		kid:    "northwind-" + randomHex(4),
		grants: map[string]*grant{},
		issued: map[string][]string{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+tenantPath+"/.well-known/openid-configuration", f.serveDiscovery)
	mux.HandleFunc("GET "+tenantPath+"/keys", f.serveKeys)
	mux.HandleFunc("POST "+tenantPath+"/token", f.serveToken)
	srv := httptest.NewUnstartedServer(mux)
	f.url = "http://" + srv.Listener.Addr().String() + tenantPath
	srv.Start()
	t.Cleanup(srv.Close)
	return f
}

func (f *fakeIssuer) serveDiscovery(w http.ResponseWriter, _ *http.Request) {
	doc := map[string]any{"issuer": f.url}
	doc["authorization_endpoint"] = f.url + "/authorize"
	doc["token_endpoint"] = f.url + "/token"
	doc["jwks_uri"] = f.url + "/keys"
	doc["response_types_supported"] = []string{"code"}
	doc["subject_types_supported"] = []string{"pairwise"}
	doc["id_token_signing_alg_values_supported"] = []string{"RS256"}
	doc["code_challenge_methods_supported"] = []string{"S256"}
	doc["token_endpoint_auth_methods_supported"] = []string{"client_secret_post", "private_key_jwt"}
	writeJSON(w, http.StatusOK, doc)
}

func (f *fakeIssuer) serveKeys(w http.ResponseWriter, _ *http.Request) {
	key := map[string]any{"kty": "RSA", "use": "sig", "alg": "RS256", "kid": f.kid}
	key["n"] = b64.EncodeToString(f.key.N.Bytes())
	key["e"] = b64.EncodeToString(big.NewInt(int64(f.key.E)).Bytes())
	writeJSON(w, http.StatusOK, map[string]any{"keys": []any{key}})
}

// serveToken records the request, then exchanges the code only for a client that
// authenticates as design.md says the registry does.
func (f *fakeIssuer) serveToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	form := r.PostForm
	f.mu.Lock()
	f.requests = append(f.requests, tokenRequest{form: form, authorization: r.Header.Get("Authorization")})
	f.mu.Unlock()

	if form.Get("grant_type") != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	_, hasSecret := form["client_secret"]
	authenticated := form.Get("client_id") == consoleClientID && !hasSecret &&
		r.Header.Get("Authorization") == "" &&
		form.Get("client_assertion_type") == jwtBearer && form.Get("client_assertion") != ""
	if !authenticated {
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

// idToken is a good RS256 ID token for the grant, with the claims Entra sends.
func (f *fakeIssuer) idToken(g *grant) string {
	now := time.Now()
	claims := map[string]any{
		"iss":   f.url,
		"aud":   consoleClientID,
		"sub":   "northwind-pairwise-" + randomString(12),
		"oid":   g.subject,
		"name":  "Robin Hale",
		"nonce": g.nonce,
		"iat":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
	}
	header := map[string]any{"typ": "JWT", "alg": "RS256", "kid": f.kid}
	input := segment(header) + "." + segment(claims)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return input + "." + b64.EncodeToString(sig)
}

// authorize plays the person at the issuer's authorization endpoint: it checks the
// URL the registry sent the browser to, with the expanded client ID, and returns
// the code the issuer would send back to the callback.
func (f *fakeIssuer) authorize(t *testing.T, authURL *url.URL, subject string) string {
	t.Helper()
	endpoint := authURL.Scheme + "://" + authURL.Host + authURL.Path
	if endpoint != f.url+"/authorize" {
		t.Fatalf("sign-in went to %s, want the issuer's authorization endpoint", endpoint)
	}
	q := authURL.Query()
	for name, want := range map[string]string{
		"response_type":         "code",
		"client_id":             consoleClientID,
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
		subject:     subject,
	}
	return code
}

// tokenRequestCount is how many requests have reached the token endpoint, for
// tokenRequestsSince.
func (f *fakeIssuer) tokenRequestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// tokenRequestsSince is every token request after the first mark.
func (f *fakeIssuer) tokenRequestsSince(mark int) []tokenRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests[mark:])
}

// tokensFor is the ID token and access token the issuer gave for code, if any.
func (f *fakeIssuer) tokensFor(code string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.issued[code])
}

// lockedBuffer is where the registry logs.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// events are the JSON lines whose msg is msg, in order.
func (l *lockedBuffer) events(msg string) []map[string]any {
	var found []map[string]any
	for line := range strings.Lines(l.String()) {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry["msg"] == msg {
			found = append(found, entry)
		}
	}
	return found
}

// newLog is a logger that writes every level, as JSON lines, into the buffer.
func newLog() (*lockedBuffer, *slog.Logger) {
	buf := &lockedBuffer{}
	return buf, slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// wantOneFailure wants exactly one identity.assertion_failed line in log, at warn,
// with the azure_vm source's name, and returns it.
func wantOneFailure(t *testing.T, log *lockedBuffer) map[string]any {
	t.Helper()
	lines := log.events("identity.assertion_failed")
	if len(lines) != 1 {
		t.Fatalf("%d identity.assertion_failed lines, want 1:\n%s", len(lines), log.String())
	}
	line := lines[0]
	if line["level"] != "WARN" {
		t.Errorf("identity.assertion_failed is at level %v, want WARN", line["level"])
	}
	if line["source"] != "azure_vm" {
		t.Errorf("identity.assertion_failed has source %v, want azure_vm", line["source"])
	}
	return line
}

// wantStatus wants the line's status to be want, as a number or as its digits.
func wantStatus(t *testing.T, line map[string]any, want int) {
	t.Helper()
	switch got := line["status"].(type) {
	case float64:
		if got == float64(want) {
			return
		}
	case string:
		if got == strconv.Itoa(want) {
			return
		}
	}
	t.Errorf("identity.assertion_failed has status %v, want %d", line["status"], want)
}

// wantNoneOf wants no line of log to hold any of the values, each named by what it
// is.
func wantNoneOf(t *testing.T, log *lockedBuffer, values map[string]string) {
	t.Helper()
	out := log.String()
	for what, value := range values {
		if strings.Contains(out, value) {
			t.Errorf("the log holds %s:\n%s", what, out)
		}
	}
}

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, as AURO-71's do.

func mustExec(t *testing.T, d *dbtest.DB, sql string) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func sessionCount(t *testing.T, d *dbtest.DB) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM auth.session`).Scan(&n); err != nil {
		t.Fatalf("count auth.session: %v", err)
	}
	return n
}

// setSeedIssuer makes the Northwind seed put its people under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	var name string
	if err := d.Pool.QueryRow(t.Context(), `SELECT current_database()::text`).Scan(&name); err != nil {
		t.Fatalf("read the database's name: %v", err)
	}
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = `+sqlLiteral(issuer))
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func writeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "issuers.entra.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write the issuer file: %v", err)
	}
	return path
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func segment(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b64.EncodeToString(data)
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

// newSubject is an Entra object ID no one has signed in with.
func newSubject() string {
	return "northwind-" + randomString(12)
}
