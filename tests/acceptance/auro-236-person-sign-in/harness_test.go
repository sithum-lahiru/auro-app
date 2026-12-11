//go:build acceptance

package personsignin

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

// secretEnv names the client secret in the issuer file these tests write.
const secretEnv = "NORTHWIND_CLIENT_SECRET"

// sessionCookie is the session cookie's name. Every registry here has an
// http:// public URL on this machine, so it has no __Host- prefix.
const sessionCookie = "auro_session"

// refusedEvent is the msg of the line the registry logs for a refused sign-in.
const refusedEvent = "auth.refused"

// issuerFile is the issuer file every registry here reads: one issuer, which
// people sign in with, laid out as AURO-71's design describes it, with groups
// from a claim of their own. It takes the issuer's URL, the client ID and the
// name of the secret's env var.
const issuerFile = `login: northwind
issuers:
  northwind:
    url: %s
    client_id: %s
    scopes: [openid, profile]
    credential: { kind: secret, env: %s }
    claims: { subject: sub, name: name, roles: roles, groups: groups }
`

// env is one migrated database with the Northwind seed under a fake issuer, and
// the registry's login on it, made as AURO-71's design says.
type env struct {
	db     *dbtest.DB
	issuer *fakeIssuer
	dbURL  string // DATABASE_URL for the registry's login
}

func newEnv(t *testing.T) *env {
	t.Helper()
	registryBinary(t)
	iss := newFakeIssuer(t)
	d := dbtest.New(t)
	setSeedIssuer(t, d, iss.url)
	d.Seed(t)

	// A name of its own, as AURO-134's tests make it, so no other login can clash
	// with it: roles belong to the whole server, and this suite makes two envs.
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

// start runs a registry on a free port until the test ends, with AURO-71's
// configuration and nothing else, and waits until /healthz answers.
func (e *env) start(t *testing.T) *registry {
	t.Helper()
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	file := filepath.Join(t.TempDir(), "issuers.yaml")
	if err := os.WriteFile(file, fmt.Appendf(nil, issuerFile, e.issuer.url, clientID, secretEnv), 0o600); err != nil {
		t.Fatalf("write the issuer file: %v", err)
	}
	r := launch(t, map[string]string{
		"ADDR":              addr,
		"AURO_PUBLIC_URL":   "http://" + addr,
		"AURO_ISSUERS_FILE": file,
		"DATABASE_URL":      e.dbURL,
		secretEnv:           e.issuer.secret,
	})
	r.issuer = e.issuer
	r.waitHealthy(t)
	return r
}

// registry is one running registry binary.
type registry struct {
	base     string // where the test reaches it
	issuer   *fakeIssuer
	cmd      *exec.Cmd
	stdout   *lockedBuffer
	stderr   *lockedBuffer
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
}

// launch starts the binary with exactly vars as its environment, and stops it
// when the test ends.
func launch(t *testing.T, vars map[string]string) *registry {
	t.Helper()
	r := &registry{
		base:   "http://" + vars["ADDR"],
		stdout: &lockedBuffer{},
		stderr: &lockedBuffer{},
		done:   make(chan struct{}),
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

// failurePage is the body of the page a callback with an unknown state gets,
// which AURO-71's "one page for every failure" makes the one failure page. It
// adds an auth.refused line of its own.
func (r *registry) failurePage(t *testing.T) []byte {
	t.Helper()
	resp := r.browser().callback(t, randomState(), "northwind-code-unknown")
	wantStatus(t, resp, http.StatusBadRequest)
	return resp.body
}

// refusal is a sign-in that should be refused: the callback's answer, and the
// auth.refused lines the registry logged for it.
type refusal struct {
	cb    response
	lines []map[string]any
}

// refusedSignIn runs a whole sign-in with spec in a fresh browser, and waits up
// to 5 s for the auth.refused line it should add. It fails the test if the
// registry never exchanged the code, since it then never had a token to resolve
// a principal from.
func (r *registry) refusedSignIn(t *testing.T, spec tokenSpec) refusal {
	t.Helper()
	before := len(r.events(refusedEvent))
	code, cb := r.browser().attempt(t, spec)
	if !r.issuer.exchanged(code) {
		t.Fatalf("the registry never exchanged the code, so it never had a token (the callback answered %d):\n%s",
			cb.status, r.tail())
	}
	lines := r.waitForEvents(t, refusedEvent, before+1)
	return refusal{cb: cb, lines: lines[before:]}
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

// get is one GET with the browser's cookies, and keeps the cookies the answer
// sets.
func (b *browser) get(t *testing.T, path string) response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, b.r.base+path, nil)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	b.mu.Lock()
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	b.mu.Unlock()

	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v\nregistry output:\n%s", path, err, b.r.tail())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the answer to GET %s: %v", path, err)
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

// startLogin requests /auth/login, wants a 302, and returns where it sent the
// browser and the state it sent. The browser keeps the login cookie.
func (b *browser) startLogin(t *testing.T) (authURL *url.URL, state string) {
	t.Helper()
	resp := b.get(t, "/auth/login")
	if resp.status != http.StatusFound {
		t.Fatalf("/auth/login answered %d, want 302:\n%s\nregistry output:\n%s", resp.status, resp.body, b.r.tail())
	}
	loc, err := url.Parse(resp.header.Get("Location"))
	if err != nil {
		t.Fatalf("/auth/login's Location is not a URL: %v", err)
	}
	return loc, loc.Query().Get("state")
}

func (b *browser) callback(t *testing.T, state, code string) response {
	t.Helper()
	return b.get(t, "/auth/callback?"+url.Values{"state": {state}, "code": {code}}.Encode())
}

// attempt runs a whole sign-in and returns the code the issuer gave and the
// callback's answer, whatever it is.
func (b *browser) attempt(t *testing.T, spec tokenSpec) (code string, cb response) {
	t.Helper()
	authURL, state := b.startLogin(t)
	code = b.r.issuer.authorize(t, authURL, spec)
	return code, b.callback(t, state, code)
}

// signIn runs a whole sign-in, wants it to succeed with a 302 that sets a
// session cookie, and returns the cookie's value.
func (b *browser) signIn(t *testing.T, spec tokenSpec) string {
	t.Helper()
	_, cb := b.attempt(t, spec)
	if cb.status != http.StatusFound {
		t.Fatalf("the callback answered %d, want 302:\n%s\nregistry output:\n%s", cb.status, cb.body, b.r.tail())
	}
	if !cb.sets(sessionCookie) {
		t.Fatalf("the callback set no %s cookie; it set %q", sessionCookie, cb.header.Values("Set-Cookie"))
	}
	return cb.cookie(sessionCookie).Value
}
