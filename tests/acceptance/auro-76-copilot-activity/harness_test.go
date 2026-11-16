//go:build acceptance

package copilotactivity

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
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

// secretEnv names the client secret in the issuer file every registry here gets.
// Nobody signs in through it: discovery is lazy (console-login), so the issuer
// is a URL on this machine that nothing listens on.
const secretEnv = "NORTHWIND_CLIENT_SECRET"

// The two values this change adds to the registry's configuration.
const (
	tokenHashEnv  = "AURO_CONNECT_TOKEN_SHA256"
	authorizerEnv = "AURO_AUTHORIZER_ADDR"
)

var b64 = base64.RawURLEncoding

// env is one migrated database with the Northwind seed, the registry's login on
// it, a fake Authorizer reading it, and Connect's token.
type env struct {
	db        *dbtest.DB
	dbURL     string // DATABASE_URL for auro_registry_login
	issuerURL string // the console's issuer, and auro.seed_issuer
	authz     *fakeAuthorizer
	token     string // Connect's token: 32 random bytes, base64url
	tokenHash string // its SHA-256 in hex, as AURO_CONNECT_TOKEN_SHA256 holds it
}

// newEnv seeds a new database with seed's auro.seed_* settings, which may be nil.
func newEnv(t *testing.T, seed map[string]string) *env {
	t.Helper()
	registryBinary(t)
	issuerURL := fmt.Sprintf("http://127.0.0.1:%d/realms/northwind", freePort(t))
	d := newSeededDB(t, issuerURL, seed)

	password := randomString(24)
	mustExec(t, d, "CREATE ROLE auro_registry_login LOGIN PASSWORD '"+password+"' IN ROLE auro_registry")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword("auro_registry_login", password)

	token := randomString(32)
	return &env{
		db:        d,
		dbURL:     u.String(),
		issuerURL: issuerURL,
		authz:     newFakeAuthorizer(t, d),
		token:     token,
		tokenHash: sha256Hex(token),
	}
}

// vars is a complete configuration for a registry on a free port: AURO-71's four
// values and the issuer's secret, plus this change's two. Nothing else.
func (e *env) vars(t *testing.T) map[string]string {
	t.Helper()
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	return map[string]string{
		"ADDR":              addr,
		"AURO_PUBLIC_URL":   "http://" + addr,
		"AURO_ISSUERS_FILE": writeIssuerFile(t, e.issuerURL),
		"DATABASE_URL":      e.dbURL,
		secretEnv:           "northwind-client-secret-" + randomString(18),
		tokenHashEnv:        e.tokenHash,
		authorizerEnv:       e.authz.addr,
	}
}

// writeIssuerFile writes AURO-71's issuer file for one issuer at issuerURL.
func writeIssuerFile(t *testing.T, issuerURL string) string {
	t.Helper()
	body := fmt.Sprintf(`login: northwind
issuers:
  northwind:
    url: %s
    client_id: auro-registry
    scopes: [openid, profile]
    credential: { kind: secret, env: %s }
    claims: { subject: sub, name: name, roles: roles, groups: groups }
`, issuerURL, secretEnv)
	path := filepath.Join(t.TempDir(), "issuers.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write the issuer file: %v", err)
	}
	return path
}

// stack is an env with a registry serving on it.
type stack struct {
	*env
	r *registry
}

// serve starts a registry on e with a complete configuration, until the test
// ends, and waits until /healthz answers.
func (e *env) serve(t *testing.T) *stack {
	t.Helper()
	r := launch(t, e.vars(t))
	r.waitHealthy(t)
	return &stack{env: e, r: r}
}

// registry is one running registry binary.
type registry struct {
	base     string // http:// and ADDR
	cmd      *exec.Cmd
	stdout   *lockedBuffer
	stderr   *lockedBuffer
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
}

// launch starts the binary with exactly vars as its environment.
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
			t.Fatalf("the registry exited before serving (%v):\n%s", r.waitErr, r.tail())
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
			t.Fatalf("the registry did not answer /healthz with 200 within 30 s:\n%s", r.tail())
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

// eventually polls cond for up to 5 s, and reports whether it came true.
func eventually(cond func() bool) bool {
	deadline := time.Now().Add(5 * time.Second)
	for {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// runToExit runs the binary with exactly vars and waits for it to exit. A binary
// still running after 20 s has started to serve, which fails the test.
func runToExit(t *testing.T, vars map[string]string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, registryBinary(t))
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
	status int
	header http.Header
	body   []byte
}

// send is one request. A []byte body is sent as it is, and any other non-nil
// body as JSON.
func (r *registry) send(ctx context.Context, method, path string, header http.Header, body any) (response, error) {
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return response{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, reader)
	if err != nil {
		return response{}, err
	}
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return response{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return response{}, err
	}
	return response{status: resp.StatusCode, header: resp.Header, body: data}, nil
}

func (r *registry) do(t *testing.T, method, path string, header http.Header, body any) response {
	t.Helper()
	resp, err := r.send(t.Context(), method, path, header, body)
	if err != nil {
		t.Fatalf("%s %s: %v\nregistry output:\n%s", method, path, err, r.tail())
	}
	return resp
}

func wantStatus(t *testing.T, resp response, want int) {
	t.Helper()
	if resp.status != want {
		t.Fatalf("answered %d, want %d:\n%s", resp.status, want, resp.body)
	}
}

// wantProblem wants status and a Problem as api-conventions describes it:
// application/problem+json, a type, a status equal to the response's, and a
// non-empty title. An empty typ accepts any non-empty type.
func wantProblem(t *testing.T, resp response, status int, typ string) {
	t.Helper()
	if resp.status != status {
		t.Fatalf("answered %d, want %d with type %q:\n%s", resp.status, status, typ, resp.body)
	}
	contentType := resp.header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/problem+json" {
		t.Errorf("the %d's Content-Type is %q, want application/problem+json", status, contentType)
	}
	body := problemOf(resp)
	if body == nil {
		t.Fatalf("the %d's body is not a JSON object:\n%s", status, resp.body)
	}
	if got, ok := body["status"].(float64); !ok || got != float64(status) {
		t.Errorf("the body's status is %v, want %d", body["status"], status)
	}
	if title, ok := body["title"].(string); !ok || strings.TrimSpace(title) == "" {
		t.Errorf("the body's title is %v, want a sentence", body["title"])
	}
	got, _ := body["type"].(string)
	switch {
	case got == "":
		t.Errorf("the body's type is %v, want a type", body["type"])
	case typ != "" && got != typ:
		t.Errorf("the body's type is %q, want %q", got, typ)
	}
}

// problemOf is the response's body as a JSON object, or nil.
func problemOf(resp response) map[string]any {
	var body map[string]any
	if json.Unmarshal(resp.body, &body) != nil {
		return nil
	}
	return body
}

// problemType is the Problem's type, or "".
func problemType(resp response) string {
	typ, _ := problemOf(resp)["type"].(string)
	return typ
}

// decode is the response's JSON body as a T.
func decode[T any](t *testing.T, resp response) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(resp.body, &v); err != nil {
		t.Fatalf("the %d's body doesn't decode: %v\n%s", resp.status, err, resp.body)
	}
	return v
}

// randomString is n random bytes as base64url without padding.
func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return b64.EncodeToString(b)
}

// randomHex is n random bytes in lower-case hex.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}

// sha256Hex is what AURO_CONNECT_TOKEN_SHA256 holds for a token: the SHA-256 of
// its ASCII, in hex.
func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
