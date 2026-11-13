//go:build acceptance

package consoleassertion

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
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

// The env names and values in the issuer files these tests write. Every ID is
// fictional.
const (
	secretEnv        = "NORTHWIND_CLIENT_SECRET"
	clientIDEnv      = "NORTHWIND_CONSOLE_CLIENT_ID"
	consoleClientID  = "00000000-0000-4000-8000-00000000a119"
	identityEnv      = "NORTHWIND_CONSOLE_IDENTITY_CLIENT_ID"
	identityClientID = "00000000-0000-4000-8000-0000000000c1"
)

// literalClientID is a client ID with nothing in it to expand.
const literalClientID = "auro-registry"

// otherIssuerURL is an issuer that no one signs in with, so nothing ever calls it.
const otherIssuerURL = "https://login.northwind.test/northwind-tenant/v2.0"

// tenantPath is where the fake issuer's identifier ends, as Entra's does.
const tenantPath = "/northwind-tenant/v2.0"

// secretCredential is a client secret, as laptops and DAE sign in with.
const secretCredential = "{ kind: secret, env: " + secretEnv + " }"

// vmCredential is the assertion UAT signs in with: a token from the VM's
// identity, whose client ID is in identityEnv.
const vmCredential = "{ kind: assertion, source: azure_vm, env: " + identityEnv + " }"

// issuer is one issuer's block in the file, laid out as design.md's Entra block.
func issuer(name, issuerURL, clientID, credential string) string {
	return fmt.Sprintf(`  %s:
    url: %s
    client_id: %s
    scopes: [openid, profile]
    credential: %s
    claims: { subject: oid, name: name, roles: roles, groups: roles }
`, name, issuerURL, clientID, credential)
}

// issuerFile signs people in with the issuer named login, and holds every block.
func issuerFile(login string, blocks ...string) string {
	return "login: " + login + "\nissuers:\n" + strings.Join(blocks, "")
}

func writeIssuerFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "issuers.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write the issuer file: %v", err)
	}
	return path
}

// env is one migrated database with a login for the registry, made as AURO-71's
// harness makes it, and a fake issuer that answers discovery.
type env struct {
	dbURL     string
	issuerURL string
	secret    string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	registryBinary(t)
	d := dbtest.New(t)

	// A name of its own, so no other test's login can clash with it.
	role := "auro_registry_login_" + randomHex(6)
	password := randomString(24)
	if _, err := d.Pool.Exec(t.Context(), "CREATE ROLE "+role+" LOGIN PASSWORD '"+password+"' IN ROLE auro_registry"); err != nil {
		t.Fatalf("create the registry's login: %v", err)
	}
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(role, password)
	return &env{
		dbURL:     u.String(),
		issuerURL: newDiscoveryIssuer(t),
		secret:    "northwind-client-secret-" + randomString(18),
	}
}

// vars is a complete configuration for a registry on a free port that reads
// file: the env AURO-71's design names, the client secret, and the identity's
// client ID. A test deletes or empties one to see it refused.
func (e *env) vars(t *testing.T, file string) map[string]string {
	t.Helper()
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	return map[string]string{
		"ADDR":              addr,
		"AURO_PUBLIC_URL":   "http://" + addr,
		"AURO_ISSUERS_FILE": writeIssuerFile(t, file),
		"DATABASE_URL":      e.dbURL,
		secretEnv:           e.secret,
		identityEnv:         identityClientID,
	}
}

// newDiscoveryIssuer is an OIDC issuer on this machine that answers discovery and
// an empty key set, which is all a registry needs to start and to send someone to
// sign in. It returns the issuer's URL.
func newDiscoveryIssuer(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewUnstartedServer(mux)
	issuerURL := "http://" + srv.Listener.Addr().String() + tenantPath
	mux.HandleFunc("GET "+tenantPath+"/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		doc := map[string]any{"issuer": issuerURL}
		doc["authorization_endpoint"] = issuerURL + "/authorize"
		doc["token_endpoint"] = issuerURL + "/token"
		doc["jwks_uri"] = issuerURL + "/keys"
		doc["response_types_supported"] = []string{"code"}
		doc["subject_types_supported"] = []string{"pairwise"}
		doc["id_token_signing_alg_values_supported"] = []string{"RS256"}
		doc["code_challenge_methods_supported"] = []string{"S256"}
		writeJSON(w, doc)
	})
	mux.HandleFunc("GET "+tenantPath+"/keys", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"keys": []any{}})
	})
	srv.Start()
	t.Cleanup(srv.Close)
	return issuerURL
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// registry is one running registry binary.
type registry struct {
	base     string
	cmd      *exec.Cmd
	out      *lockedBuffer
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
}

// launch starts the binary with exactly vars as its environment, and stops it
// when the test ends.
func launch(t *testing.T, vars map[string]string) *registry {
	t.Helper()
	r := &registry{base: "http://" + vars["ADDR"], out: &lockedBuffer{}, done: make(chan struct{})}
	r.cmd = exec.Command(registryBinary(t))
	r.cmd.Env = envList(vars)
	r.cmd.Stdout = r.out
	r.cmd.Stderr = r.out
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

// waitHealthy waits up to 30 s for /healthz to answer 200, and fails the test if
// the registry exits first.
func (r *registry) waitHealthy(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case <-r.done:
			t.Fatalf("the registry exited before serving (%v):\n%s", r.waitErr, r.out.String())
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
			t.Fatalf("the registry did not answer /healthz with 200 within 30 s:\n%s", r.out.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// get requests path from the registry, and never follows a redirect.
func (r *registry) get(t *testing.T, path string) (int, http.Header) {
	t.Helper()
	resp, err := httpClient.Get(r.base + path)
	if err != nil {
		t.Fatalf("GET %s: %v\n%s", path, err, r.out.String())
	}
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Header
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

// randomString is n random bytes as base64url without padding.
func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return base64.RawURLEncoding.EncodeToString(b)
}

// randomHex is n random bytes as lower-case hex.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}
