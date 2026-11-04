//go:build acceptance

package consolelogin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// secretEnv names the client secret in every issuer file these tests write.
const secretEnv = "NORTHWIND_CLIENT_SECRET"

var (
	base64url43 = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	linksHome   = regexp.MustCompile(`href\s*=\s*["']/["']`)
)

// env is one migrated database, seeded under one fake issuer, with the registry's
// login made as design.md says.
type env struct {
	db         *dbtest.DB
	issuer     *fakeIssuer
	dbURL      string // DATABASE_URL for auro_registry_login
	dbPassword string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	registryBuild(t)
	iss := newFakeIssuer(t, true)
	d := dbtest.New(t)
	setSeedIssuer(t, d, iss.url)
	d.Seed(t)

	password := randomString(24)
	mustExec(t, d, "CREATE ROLE auro_registry_login LOGIN PASSWORD '"+password+"' IN ROLE auro_registry")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword("auro_registry_login", password)
	return &env{db: d, issuer: iss, dbURL: u.String(), dbPassword: password}
}

// claimNames are the issuer's names for Auro's four claims.
type claimNames struct{ subject, name, roles, groups string }

// defaultClaims is design.md's Keycloak block, except that groups come from a
// groups claim of their own, so the group scenarios can set them apart from roles.
var defaultClaims = claimNames{subject: "sub", name: "name", roles: "roles", groups: "groups"}

func issuerYAML(issuerURL string, claims claimNames) string {
	return fmt.Sprintf(`login: northwind
issuers:
  northwind:
    url: %s
    client_id: %s
    scopes: [openid, profile]
    credential: { kind: secret, env: %s }
    claims: { subject: %s, name: %s, roles: %s, groups: %s }
`, issuerURL, clientID, secretEnv, claims.subject, claims.name, claims.roles, claims.groups)
}

func writeIssuerFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "issuers.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write the issuer file: %v", err)
	}
	return path
}

// vars is a complete configuration for a registry on a free port: the env
// design.md names and nothing else. An empty publicURL means the registry's own
// origin.
func (e *env) vars(t *testing.T, iss *fakeIssuer, claims claimNames, publicURL string) map[string]string {
	t.Helper()
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	if publicURL == "" {
		publicURL = "http://" + addr
	}
	return map[string]string{
		"ADDR":              addr,
		"AURO_PUBLIC_URL":   publicURL,
		"AURO_ISSUERS_FILE": writeIssuerFile(t, issuerYAML(iss.url, claims)),
		"DATABASE_URL":      e.dbURL,
		secretEnv:           iss.secret,
	}
}

// setup is how a test wants its registry. The zero value is a registry on its own
// origin, signing people in with the env's issuer and defaultClaims.
type setup struct {
	publicURL string
	issuer    *fakeIssuer
	claims    claimNames
}

// start runs a registry until the test ends, and waits until /healthz answers.
func (e *env) start(t *testing.T, s setup) *registry {
	t.Helper()
	iss := s.issuer
	if iss == nil {
		iss = e.issuer
	}
	claims := s.claims
	if claims == (claimNames{}) {
		claims = defaultClaims
	}
	r := launch(t, e.vars(t, iss, claims, s.publicURL))
	r.issuer = iss
	r.waitHealthy(t)
	return r
}

// registry is one running registry binary.
type registry struct {
	base      string // where the test reaches it
	publicURL string // AURO_PUBLIC_URL
	issuer    *fakeIssuer
	cmd       *exec.Cmd
	stdout    *lockedBuffer
	stderr    *lockedBuffer
	done      chan struct{}
	waitErr   error
	stopOnce  sync.Once
}

// launch starts the binary with exactly vars as its environment.
func launch(t *testing.T, vars map[string]string) *registry {
	t.Helper()
	r := &registry{
		base:      "http://" + vars["ADDR"],
		publicURL: vars["AURO_PUBLIC_URL"],
		stdout:    &lockedBuffer{},
		stderr:    &lockedBuffer{},
		done:      make(chan struct{}),
	}
	r.cmd = exec.Command(registryBuild(t).binary)
	r.cmd.Env = envList(vars)
	r.cmd.Stdout = r.stdout
	r.cmd.Stderr = r.stderr
	if err := r.cmd.Start(); err != nil {
		t.Fatalf("start the registry: %v", err)
	}
	go func() {
		r.waitErr = r.cmd.Wait()
		close(r.done)
	}()
	t.Cleanup(r.stop)
	return r
}

func (r *registry) stop() {
	r.stopOnce.Do(func() {
		_ = r.cmd.Process.Signal(os.Interrupt)
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
			_ = r.cmd.Process.Kill()
			<-r.done
		}
	})
}

func (r *registry) waitHealthy(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case <-r.done:
			t.Fatalf("the registry exited before serving (%v):\n%s", r.waitErr, r.output())
		default:
		}
		resp, err := httpClient.Get(r.base + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the registry did not answer /healthz with 200 within 30 s:\n%s", r.output())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// output is everything the registry has written, stdout then stderr.
func (r *registry) output() string {
	return r.stdout.String() + r.stderr.String()
}

// tail is the end of output, for failure messages.
func (r *registry) tail() string {
	out := r.output()
	if len(out) > 4000 {
		out = "..." + out[len(out)-4000:]
	}
	return out
}

// events are the JSON log lines on stdout whose msg is msg, in order.
func (r *registry) events(msg string) []map[string]any {
	var found []map[string]any
	for line := range strings.Lines(r.stdout.String()) {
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

// waitForEvents waits up to 5 s for at least n events, and returns those there are.
func (r *registry) waitForEvents(t *testing.T, msg string, n int) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		found := r.events(msg)
		if len(found) >= n || time.Now().After(deadline) {
			return found
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (r *registry) https() bool {
	return strings.HasPrefix(r.publicURL, "https://")
}

func (r *registry) sessionCookieName() string {
	if r.https() {
		return "__Host-auro_session"
	}
	return "auro_session"
}

func (r *registry) loginCookieName(state string) string {
	prefix := "auro_login_"
	if r.https() {
		prefix = "__Host-auro_login_"
	}
	if len(state) < 8 {
		return prefix + state
	}
	return prefix + state[:8]
}

// landing is where a redirect sends the browser: a path on this site when it points
// here, or the Location as written when it points anywhere else.
func (r *registry) landing(resp response) string {
	loc := resp.header.Get("Location")
	if rest, ok := strings.CutPrefix(loc, r.publicURL); ok && strings.HasPrefix(rest, "/") {
		return rest
	}
	return loc
}

// runToExit runs the binary with exactly vars and waits for it to exit. A binary
// still running after 20 s has started to serve, which fails the test.
func runToExit(t *testing.T, vars map[string]string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, registryBuild(t).binary, args...)
	cmd.Env = envList(vars)
	var out lockedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("the registry was still running after 20 s, so it did not refuse to start:\n%s", out.String())
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String()
	default:
		t.Fatalf("run the registry: %v", err)
		return 0, ""
	}
}

func envList(vars map[string]string) []string {
	list := make([]string, 0, len(vars))
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		list = append(list, name+"="+vars[name])
	}
	return list
}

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

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find a free port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// httpClient never follows a redirect, so every test sees each answer itself.
var httpClient = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type response struct {
	status  int
	header  http.Header
	body    []byte
	cookies []*http.Cookie
	elapsed time.Duration
}

// cookie is the response's Set-Cookie for name, or nil.
func (resp response) cookie(name string) *http.Cookie {
	for _, c := range resp.cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// sets reports whether the response sets name to a live value.
func (resp response) sets(name string) bool {
	c := resp.cookie(name)
	return c != nil && !cleared(c) && c.Value != ""
}

// clears reports whether the response deletes name.
func (resp response) clears(name string) bool {
	c := resp.cookie(name)
	return c != nil && cleared(c)
}

func cleared(c *http.Cookie) bool {
	return c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now()))
}

// browser keeps cookies by name for one registry, as a browser would for its
// origin. It ignores Secure, because the tests reach an HTTPS deployment's
// registry over plain HTTP on this machine, as its proxy would.
type browser struct {
	r       *registry
	mu      sync.Mutex
	cookies map[string]string
}

func (r *registry) browser() *browser {
	return &browser{r: r, cookies: map[string]string{}}
}

func (b *browser) setCookie(name, value string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cookies[name] = value
}

func (b *browser) cookie(name string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cookies[name]
}

// send is one request with the browser's cookies. A Host entry in header sets the
// request's Host.
func (b *browser) send(method, path string, header http.Header) (response, error) {
	req, err := http.NewRequest(method, b.r.base+path, nil)
	if err != nil {
		return response{}, err
	}
	for name, values := range header {
		if http.CanonicalHeaderKey(name) == "Host" {
			req.Host = values[0]
			continue
		}
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	b.mu.Lock()
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	b.mu.Unlock()

	start := time.Now()
	resp, err := httpClient.Do(req)
	if err != nil {
		return response{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return response{}, err
	}
	out := response{
		status:  resp.StatusCode,
		header:  resp.Header,
		body:    body,
		cookies: resp.Cookies(),
		elapsed: time.Since(start),
	}
	b.mu.Lock()
	for _, c := range out.cookies {
		if cleared(c) {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	b.mu.Unlock()
	return out, nil
}

func (b *browser) do(t *testing.T, method, path string, header http.Header) response {
	t.Helper()
	resp, err := b.send(method, path, header)
	if err != nil {
		t.Fatalf("%s %s: %v\nregistry output:\n%s", method, path, err, b.r.tail())
	}
	return resp
}

func (b *browser) get(t *testing.T, path string) response {
	t.Helper()
	return b.do(t, http.MethodGet, path, nil)
}

// post is what a browser sends for a form POST from the console's own page.
func (b *browser) post(t *testing.T, path string) response {
	t.Helper()
	return b.do(t, http.MethodPost, path, http.Header{
		"Sec-Fetch-Site": {"same-origin"},
		"Origin":         {b.r.publicURL},
	})
}

// login is one answer from /auth/login: where it sent the browser, and the login
// cookie it set, decoded.
type login struct {
	resp       response
	authURL    *url.URL
	state      string
	nonce      string
	cookieName string
	setCookie  *http.Cookie
	raw        map[string]any
	payload    loginPayload
}

type loginPayload struct{ state, nonce, verifier, returnTo string }

// startLogin requests /auth/login, with return_to when it isn't empty.
func (b *browser) startLogin(t *testing.T, returnTo string) login {
	t.Helper()
	path := "/auth/login"
	if returnTo != "" {
		path += "?" + url.Values{"return_to": {returnTo}}.Encode()
	}
	return b.r.parseLogin(t, b.get(t, path))
}

// parseLogin wants a 302 and a login cookie named for the state, whose value is
// base64url of a JSON object with four strings, as design.md's cookie table says.
func (r *registry) parseLogin(t *testing.T, resp response) login {
	t.Helper()
	if resp.status != http.StatusFound {
		t.Fatalf("/auth/login answered %d, want 302:\n%s\nregistry output:\n%s", resp.status, resp.body, r.tail())
	}
	authURL, err := url.Parse(resp.header.Get("Location"))
	if err != nil {
		t.Fatalf("/auth/login's Location is not a URL: %v", err)
	}
	q := authURL.Query()
	l := login{resp: resp, authURL: authURL, state: q.Get("state"), nonce: q.Get("nonce")}
	l.cookieName = r.loginCookieName(l.state)
	l.setCookie = resp.cookie(l.cookieName)
	if l.setCookie == nil {
		t.Fatalf("/auth/login set no cookie named %s; it set %q", l.cookieName, resp.header.Values("Set-Cookie"))
	}
	data, err := b64.DecodeString(l.setCookie.Value)
	if err != nil {
		t.Fatalf("the login cookie is not base64url without padding: %v", err)
	}
	if err := json.Unmarshal(data, &l.raw); err != nil {
		t.Fatalf("the login cookie does not decode to a JSON object: %v", err)
	}
	for name, field := range map[string]*string{
		"state":     &l.payload.state,
		"nonce":     &l.payload.nonce,
		"verifier":  &l.payload.verifier,
		"return_to": &l.payload.returnTo,
	} {
		value, ok := l.raw[name].(string)
		if !ok {
			t.Fatalf("the login cookie's %s is %v, want a string", name, l.raw[name])
		}
		*field = value
	}
	return l
}

// tampered is the login cookie's value with one field changed, as anyone holding
// the browser could write it: the cookie isn't signed.
func (l login) tampered(t *testing.T, name, value string) string {
	t.Helper()
	changed := maps.Clone(l.raw)
	changed[name] = value
	data, err := json.Marshal(changed)
	if err != nil {
		t.Fatalf("encode the login cookie: %v", err)
	}
	return b64.EncodeToString(data)
}

func callbackPath(state, code string) string {
	return "/auth/callback?" + url.Values{"state": {state}, "code": {code}}.Encode()
}

func (b *browser) callback(t *testing.T, state, code string) response {
	t.Helper()
	return b.get(t, callbackPath(state, code))
}

// issuerError is the callback an issuer sends when the person cancels.
func (b *browser) issuerError(t *testing.T, state string) response {
	t.Helper()
	return b.get(t, "/auth/callback?"+url.Values{"error": {"access_denied"}, "state": {state}}.Encode())
}

type signedIn struct {
	login    login
	code     string
	callback response
	cookie   string // the session cookie's value
}

// signIn runs a whole sign-in and wants it to succeed.
func (b *browser) signIn(t *testing.T, returnTo string, spec tokenSpec) signedIn {
	t.Helper()
	l := b.startLogin(t, returnTo)
	code := b.r.issuer.authorize(t, l.authURL, spec)
	cb := b.callback(t, l.state, code)
	if cb.status != http.StatusFound {
		t.Fatalf("the callback answered %d, want 302:\n%s\nregistry output:\n%s", cb.status, cb.body, b.r.tail())
	}
	name := b.r.sessionCookieName()
	if !cb.sets(name) {
		t.Fatalf("the callback set no %s cookie; it set %q", name, cb.header.Values("Set-Cookie"))
	}
	return signedIn{login: l, code: code, callback: cb, cookie: cb.cookie(name).Value}
}

// attempt runs a whole sign-in and returns the callback's answer, whatever it is.
func (b *browser) attempt(t *testing.T, spec tokenSpec) (login, string, response) {
	t.Helper()
	l := b.startLogin(t, "")
	code := b.r.issuer.authorize(t, l.authURL, spec)
	return l, code, b.callback(t, l.state, code)
}

func wantStatus(t *testing.T, resp response, want int) {
	t.Helper()
	if resp.status != want {
		t.Fatalf("answered %d, want %d:\n%s", resp.status, want, resp.body)
	}
}

// wantProblem wants a status, no redirect, and a Problem body that carries the
// status and a title, as design.md says every body the middleware writes does.
func wantProblem(t *testing.T, resp response, status int) {
	t.Helper()
	wantStatus(t, resp, status)
	if loc := resp.header.Get("Location"); loc != "" {
		t.Errorf("the %d carries Location %q, want none", status, loc)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("the %d body is not a JSON object: %v\n%s", status, err, resp.body)
	}
	if got, ok := body["status"].(float64); !ok || got != float64(status) {
		t.Errorf("the body's status is %v, want %d", body["status"], status)
	}
	if title, ok := body["title"].(string); !ok || strings.TrimSpace(title) == "" {
		t.Errorf("the body's title is %v, want a sentence", body["title"])
	}
}

// headerHas reports whether one of name's comma-separated values is token.
func headerHas(h http.Header, name, token string) bool {
	for _, value := range h.Values(name) {
		for part := range strings.SplitSeq(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}
