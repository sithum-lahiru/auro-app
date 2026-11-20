//go:build acceptance

package signout

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// secretEnv names the client secret in every issuer file these tests write.
const secretEnv = "NORTHWIND_CLIENT_SECRET"

// sessionCookie is the session cookie's name. Every registry here has an
// http:// public URL on this machine, so it has no __Host- prefix.
const sessionCookie = "auro_session"

// The claims mappings the issuer files use, as they go inside the braces.
const (
	// keycloakClaims is AURO-71's mapping, with groups from a claim of their own.
	keycloakClaims = "subject: sub, name: name, roles: roles, groups: groups"
	// withLogoutHint adds the logout hint claim design.md gives Entra's file.
	withLogoutHint = keycloakClaims + ", logout_hint: login_hint"
	// entraClaims is the "the claim is named" scenario's mapping, word for word.
	entraClaims = "subject: oid, name: name, roles: roles, groups: roles, logout_hint: login_hint"
)

// issuerFile is the issuer's entry in the file a registry reads. An empty claims
// is keycloakClaims.
type issuerFile struct {
	claims      string
	idTokenHint bool
}

// The four mixes of the two settings this change adds.
var (
	plainFile   = issuerFile{}                                          // neither, as before this change
	idTokenFile = issuerFile{idTokenHint: true}                         // id_token_hint only, as Keycloak's
	hintFile    = issuerFile{claims: withLogoutHint}                    // a logout hint claim only, as Entra's
	bothFile    = issuerFile{claims: withLogoutHint, idTokenHint: true} // both
)

// yaml is the whole file: one issuer at issuerURL, which people sign in with,
// laid out as AURO-71's design and this change's design.md describe it.
func (f issuerFile) yaml(issuerURL string) string {
	claims := f.claims
	if claims == "" {
		claims = keycloakClaims
	}
	body := fmt.Sprintf(`login: northwind
issuers:
  northwind:
    url: %s
    client_id: %s
    scopes: [openid, profile]
    credential: { kind: secret, env: %s }
    claims: { %s }
`, issuerURL, clientID, secretEnv, claims)
	if f.idTokenHint {
		body += "    id_token_hint: true\n"
	}
	return body
}

// env is one migrated database with the Northwind seed under a fake issuer, and
// the registry's login on it, made as AURO-71's design says.
type env struct {
	db     *dbtest.DB
	issuer *fakeIssuer // has an end-session endpoint
	dbURL  string      // DATABASE_URL for the registry's login
}

func newEnv(t *testing.T) *env {
	t.Helper()
	registryBinary(t)
	iss := newFakeIssuer(t, true)
	d := dbtest.New(t)
	setSeedIssuer(t, d, iss.url)
	d.Seed(t)

	// A name of its own, as AURO-119's tests make it, so no other test's login
	// can clash with it: roles belong to the whole server.
	role := "auro_registry_login_" + randomHex(6)
	password := randomString(24)
	mustExec(t, d, "CREATE ROLE "+role+" LOGIN PASSWORD "+sqlLiteral(password)+" IN ROLE auro_registry")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(role, password)
	return &env{db: d, issuer: iss, dbURL: u.String()}
}

// setup is how a test wants its registry. The zero value signs people in with
// the env's issuer and plainFile.
type setup struct {
	issuer *fakeIssuer
	file   issuerFile
}

// start runs a registry on a free port until the test ends, with AURO-71's
// configuration and nothing else, and waits until /healthz answers. A registry
// that refuses its issuer file fails the test here, with its output.
func (e *env) start(t *testing.T, s setup) *registry {
	t.Helper()
	iss := s.issuer
	if iss == nil {
		iss = e.issuer
	}
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	r := launch(t, map[string]string{
		"ADDR":              addr,
		"AURO_PUBLIC_URL":   "http://" + addr,
		"AURO_ISSUERS_FILE": writeFile(t, s.file.yaml(iss.url)),
		"DATABASE_URL":      e.dbURL,
		secretEnv:           iss.secret,
	})
	r.issuer = iss
	r.waitHealthy(t)
	return r
}

func writeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "issuers.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write the issuer file: %v", err)
	}
	return path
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

// launch starts the binary with exactly vars as its environment, and stops it
// when the test ends.
func launch(t *testing.T, vars map[string]string) *registry {
	t.Helper()
	r := &registry{
		base:      "http://" + vars["ADDR"],
		publicURL: vars["AURO_PUBLIC_URL"],
		stdout:    &lockedBuffer{},
		stderr:    &lockedBuffer{},
		done:      make(chan struct{}),
	}
	r.cmd = exec.Command(registryBinary(t))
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

// events are the JSON log lines whose msg is msg, in order, from stdout and then
// stderr.
func (r *registry) events(msg string) []map[string]any {
	var found []map[string]any
	for _, stream := range []*lockedBuffer{r.stdout, r.stderr} {
		for line := range strings.Lines(stream.String()) {
			var entry map[string]any
			if json.Unmarshal([]byte(line), &entry) != nil {
				continue
			}
			if entry["msg"] == msg {
				found = append(found, entry)
			}
		}
	}
	return found
}

// waitForEvents waits up to 5 s for at least n events, and returns those there
// are.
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

// landing is where a redirect sends the browser: a path on this site when it
// points here, or the Location as written when it points anywhere else.
func (r *registry) landing(resp response) string {
	loc := resp.header.Get("Location")
	if rest, ok := strings.CutPrefix(loc, r.publicURL); ok && strings.HasPrefix(rest, "/") {
		return rest
	}
	return loc
}

// wantEndSession wants a sign-out sent to the issuer's end-session endpoint with
// client_id, and a post_logout_redirect_uri back on the registry's public URL,
// and returns the Location's query. Failure messages never print the Location,
// since it may hold the ID token.
func (r *registry) wantEndSession(t *testing.T, out signedOut) url.Values {
	t.Helper()
	if got, want := endpointOf(out.location), r.issuer.endpoint("logout"); got != want {
		t.Fatalf("signed out to %s, want the issuer's end-session endpoint %s", got, want)
	}
	q := out.location.Query()
	if got := q.Get("client_id"); got != clientID {
		t.Errorf("the Location's client_id is %q, want %q", got, clientID)
	}
	if got := q.Get("post_logout_redirect_uri"); got != r.publicURL && !strings.HasPrefix(got, r.publicURL+"/") {
		t.Errorf("the Location's post_logout_redirect_uri is %q, want an address under %s", got, r.publicURL)
	}
	return q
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

func wantStatus(t *testing.T, resp response, want int) {
	t.Helper()
	if resp.status != want {
		t.Fatalf("answered %d, want %d:\n%s", resp.status, want, resp.body)
	}
}

// browser keeps cookies by name for one registry, as a browser would for its
// origin.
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

// do is one request with the browser's cookies, and keeps the cookies the
// answer sets.
func (b *browser) do(t *testing.T, method, path string, header http.Header) response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, b.r.base+path, nil)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	b.mu.Lock()
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	b.mu.Unlock()

	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v\nregistry output:\n%s", method, path, err, b.r.tail())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the answer to %s %s: %v", method, path, err)
	}
	out := response{status: resp.StatusCode, header: resp.Header, body: body, cookies: resp.Cookies()}
	b.mu.Lock()
	for _, c := range out.cookies {
		if cleared(c) {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	b.mu.Unlock()
	return out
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

// login is one answer from /auth/login: where it sent the browser, and the
// login cookie it set.
type login struct {
	authURL    *url.URL
	state      string
	nonce      string
	cookieName string
	cookie     string // the login cookie's value
}

// startLogin requests /auth/login and wants a 302 that sets a login cookie.
func (b *browser) startLogin(t *testing.T) login {
	t.Helper()
	resp := b.get(t, "/auth/login")
	if resp.status != http.StatusFound {
		t.Fatalf("/auth/login answered %d, want 302:\n%s\nregistry output:\n%s", resp.status, resp.body, b.r.tail())
	}
	authURL, err := url.Parse(resp.header.Get("Location"))
	if err != nil {
		t.Fatalf("/auth/login's Location is not a URL: %v", err)
	}
	l := login{authURL: authURL, state: authURL.Query().Get("state"), nonce: authURL.Query().Get("nonce")}
	for _, c := range resp.cookies {
		if strings.HasPrefix(c.Name, "auro_login_") && !cleared(c) {
			l.cookieName, l.cookie = c.Name, c.Value
		}
	}
	if l.cookieName == "" {
		t.Fatalf("/auth/login set no auro_login_ cookie; it set %q", resp.header.Values("Set-Cookie"))
	}
	return l
}

// decoded is the login cookie's JSON, as AURO-71's design lays it out: base64url
// without padding, of an object holding state, nonce, verifier and return_to.
func (l login) decoded(t *testing.T) map[string]any {
	t.Helper()
	data, err := b64.DecodeString(l.cookie)
	if err != nil {
		t.Fatalf("the login cookie is not base64url without padding: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("the login cookie does not decode to a JSON object: %v", err)
	}
	return raw
}

// verifier is the PKCE verifier the login cookie holds.
func (l login) verifier(t *testing.T) string {
	t.Helper()
	raw := l.decoded(t)
	v, ok := raw["verifier"].(string)
	if !ok || v == "" {
		t.Fatalf("the login cookie's verifier is %v, want a string", raw["verifier"])
	}
	return v
}

// tampered is the login cookie's value with one field changed, as anyone
// holding the browser could write it: the cookie isn't signed.
func (l login) tampered(t *testing.T, name, value string) string {
	t.Helper()
	raw := l.decoded(t)
	raw[name] = value
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("encode the login cookie: %v", err)
	}
	return b64.EncodeToString(data)
}

func (b *browser) callback(t *testing.T, state, code string) response {
	t.Helper()
	return b.get(t, "/auth/callback?"+url.Values{"state": {state}, "code": {code}}.Encode())
}

// issuerError is the callback an issuer sends when the person cancels.
func (b *browser) issuerError(t *testing.T, state string) response {
	t.Helper()
	return b.get(t, "/auth/callback?"+url.Values{"error": {"access_denied"}, "state": {state}}.Encode())
}

type signedIn struct {
	login  login
	code   string
	cookie string // the session cookie's value
}

// signIn runs a whole sign-in and wants it to succeed: a 302 from the callback
// that sets a session cookie.
func (b *browser) signIn(t *testing.T, spec tokenSpec) signedIn {
	t.Helper()
	l := b.startLogin(t)
	code := b.r.issuer.authorize(t, l.authURL, spec)
	cb := b.callback(t, l.state, code)
	if cb.status != http.StatusFound {
		t.Fatalf("the callback answered %d, want 302:\n%s\nregistry output:\n%s", cb.status, cb.body, b.r.tail())
	}
	if !cb.sets(sessionCookie) {
		t.Fatalf("the callback set no %s cookie; it set %q", sessionCookie, cb.header.Values("Set-Cookie"))
	}
	return signedIn{login: l, code: code, cookie: cb.cookie(sessionCookie).Value}
}

// attempt runs a whole sign-in and returns the callback's answer, whatever it
// is.
func (b *browser) attempt(t *testing.T, spec tokenSpec) (login, string, response) {
	t.Helper()
	l := b.startLogin(t)
	code := b.r.issuer.authorize(t, l.authURL, spec)
	return l, code, b.callback(t, l.state, code)
}

// signedOut is a 303 from POST /auth/logout, with its Location parsed.
type signedOut struct {
	resp     response
	location *url.URL
}

// signOut posts to /auth/logout from the same origin, and wants a 303.
func (b *browser) signOut(t *testing.T) signedOut {
	t.Helper()
	resp := b.post(t, "/auth/logout")
	if resp.status != http.StatusSeeOther {
		t.Fatalf("POST /auth/logout answered %d, want 303:\n%s\nregistry output:\n%s", resp.status, resp.body, b.r.tail())
	}
	loc, err := url.Parse(resp.header.Get("Location"))
	if err != nil {
		t.Fatalf("the sign-out's Location is not a URL: %v", err)
	}
	return signedOut{resp: resp, location: loc}
}
