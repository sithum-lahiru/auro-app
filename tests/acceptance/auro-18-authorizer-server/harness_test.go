//go:build acceptance

package authorizerserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// The two names grpc.health.v1.Health answers for (design.md, "The binary"): the
// process, and the process holding rules it can decide with.
const (
	healthProcess = ""
	healthDecide  = "auro.authorizer.v1.AuthorizerService"
)

// The waits design.md's test strategy fixes: for the binary to report SERVING,
// and for a decision's row, which a hook decision may write after its answer.
const (
	readyWait = 60 * time.Second
	rowWait   = 5 * time.Second
)

// The waits no scenario names: for a run of the binary that should exit at once,
// for a log line to reach stdout, and for one call.
const (
	checkWait = 10 * time.Second
	logWait   = 5 * time.Second
	callWait  = 10 * time.Second
)

// The issuers of the identities design.md's test strategy adds to the seed.
const (
	agentIssuer  = "urn:test:agents"
	peopleIssuer = "urn:test:people"
)

// testIdentities are the four identities of design.md's test strategy. The seed
// gives agents none, and each subject differs from every seed key, so a test can
// tell a logged subject from a logged key.
var testIdentities = []struct{ issuer, subject, kind, principalKey string }{
	{agentIssuer, "agent-subject-0005", "vendor", "applicant-helper"},
	{agentIssuer, "agent-subject-0006", "vendor", "m365-copilot"},
	{peopleIssuer, "person-subject-0001", "vendor", "maya.chen"},
	{peopleIssuer, "person-subject-0002", "vendor", "jordan.blake"},
}

// env is one migrated dbtest database, with a login in role auro_authorizer for
// the binary. It remembers each decision answered on it whose row no scenario
// has waited for yet.
type env struct {
	db    *dbtest.DB
	dbURL string

	mu       sync.Mutex
	answered []string
}

// newEnv is a database migrated but not seeded. The login's name is its own, so
// it can't meet another database's login on the same server.
func newEnv(t *testing.T) *env {
	t.Helper()
	authorizerBinary(t)
	d := dbtest.New(t)

	login := "auro_authorizer_login_" + randomHex(6)
	password := randomHex(16)
	mustExec(t, d, "CREATE ROLE "+login+" LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(login, password)
	return &env{db: d, dbURL: u.String()}
}

// newSeededEnv is the database behind the spec's "running Authorizer": migrated,
// loaded with the seed, and holding the four identities.
func newSeededEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.seed(t)
	return e
}

// seed loads dbtest's Seed, then adds the four identities as the owner. Their
// source is seeded, as every row the seed writes is: design.md's table names the
// issuer, subject, kind and principal, and no source.
func (e *env) seed(t *testing.T) {
	t.Helper()
	e.db.Seed(t)
	for _, id := range testIdentities {
		tag, err := e.db.Pool.Exec(t.Context(), `
			INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
			SELECT gen_random_uuid(), p.id, $1::text, $2::text, $3::text, 'seeded'::vocab.object_source, now()
			FROM registry.principal p
			WHERE p.key = $4::text`, id.issuer, id.subject, id.kind, id.principalKey)
		if err != nil {
			t.Fatalf("add the identity for %s: %v", id.principalKey, err)
		}
		if tag.RowsAffected() != 1 {
			t.Fatalf("the seed holds %d principals keyed %s, want 1", tag.RowsAffected(), id.principalKey)
		}
	}
}

// authorizer is one running cmd/authorizer, and a gRPC client for it.
type authorizer struct {
	env      *env
	addr     string
	vars     map[string]string
	cmd      *exec.Cmd
	started  time.Time
	stdout   *lockedBuffer
	stderr   *lockedBuffer
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
	conn     *grpc.ClientConn
	client   authorizerpb.AuthorizerServiceClient
	health   healthpb.HealthClient
}

// launch starts the binary on a free port, with exactly ADDR and DATABASE_URL as
// its environment, as design.md's test strategy says, and stops it when the test
// ends. It doesn't wait for the binary to serve.
func (e *env) launch(t *testing.T) *authorizer {
	t.Helper()
	addr := freeAddr(t)
	a := &authorizer{
		env:    e,
		addr:   addr,
		vars:   map[string]string{"ADDR": addr, "DATABASE_URL": e.dbURL},
		stdout: &lockedBuffer{},
		stderr: &lockedBuffer{},
		done:   make(chan struct{}),
	}
	a.cmd = exec.Command(authorizerBinary(t))
	a.cmd.Env = envList(a.vars)
	a.cmd.Stdout = a.stdout
	a.cmd.Stderr = a.stderr
	if err := a.cmd.Start(); err != nil {
		t.Fatalf("start the Authorizer: %v", err)
	}
	a.started = time.Now()
	go func() {
		a.waitErr = a.cmd.Wait()
		close(a.done)
	}()
	t.Cleanup(a.stop)

	// Insecure credentials, as design.md says. The backoff is short and flat, so
	// the client finds the server soon after it starts to listen.
	params := grpc.ConnectParams{
		Backoff:           backoff.Config{BaseDelay: 100 * time.Millisecond, Multiplier: 1, MaxDelay: 100 * time.Millisecond},
		MinConnectTimeout: 2 * time.Second,
	}
	conn, err := grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithConnectParams(params))
	if err != nil {
		t.Fatalf("make a gRPC client for %s: %v", addr, err)
	}
	a.conn = conn
	a.client = authorizerpb.NewAuthorizerServiceClient(conn)
	a.health = healthpb.NewHealthClient(conn)
	return a
}

// start launches the binary and waits until it reports SERVING for
// auro.authorizer.v1.AuthorizerService. On a seeded env, that is the spec's
// "running Authorizer".
func (e *env) start(t *testing.T) *authorizer {
	t.Helper()
	a := e.launch(t)
	a.waitServing(t, healthDecide, readyWait)
	return a
}

// stop ends the binary with SIGTERM, as a deployment does, and kills it if it is
// still there after the 30 s design.md gives its container.
func (a *authorizer) stop() {
	a.stopOnce.Do(func() {
		_ = a.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-a.done:
		case <-time.After(30 * time.Second):
			_ = a.cmd.Process.Kill()
			<-a.done
		}
		if a.conn != nil {
			_ = a.conn.Close()
		}
	})
}

// terminate sends SIGTERM and waits up to limit for the binary to exit. It
// returns the exit code, and false when the binary is still running.
func (a *authorizer) terminate(t *testing.T, limit time.Duration) (code int, exited bool) {
	t.Helper()
	if err := a.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM to the Authorizer: %v\n%s", err, a.tail())
	}
	select {
	case <-a.done:
	case <-time.After(limit):
		return 0, false
	}
	var exitErr *exec.ExitError
	switch {
	case a.waitErr == nil:
		return 0, true
	case errors.As(a.waitErr, &exitErr):
		return exitErr.ExitCode(), true
	default:
		t.Fatalf("wait for the Authorizer: %v", a.waitErr)
		return 0, false
	}
}

// waitSinceStart returns once d has passed since the binary was started.
func (a *authorizer) waitSinceStart(d time.Duration) {
	if rest := d - time.Since(a.started); rest > 0 {
		time.Sleep(rest)
	}
}

// healthOf asks grpc.health.v1.Health/Check about service, once.
func (a *authorizer) healthOf(t *testing.T, service string) (healthpb.HealthCheckResponse_ServingStatus, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	resp, err := a.health.Check(ctx, &healthpb.HealthCheckRequest{Service: service})
	if err != nil {
		return healthpb.HealthCheckResponse_UNKNOWN, err
	}
	return resp.GetStatus(), nil
}

// wantHealth checks service once, and wants the answer want.
func (a *authorizer) wantHealth(t *testing.T, service string, want healthpb.HealthCheckResponse_ServingStatus) {
	t.Helper()
	got, err := a.healthOf(t, service)
	switch {
	case err != nil:
		t.Errorf("the health check for %q failed, want %s: %v", service, want, err)
	case got != want:
		t.Errorf("the health check for %q answered %s, want %s", service, got, want)
	}
}

// waitServing waits up to limit for grpc.health.v1.Health/Check to answer SERVING
// for service.
func (a *authorizer) waitServing(t *testing.T, service string, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		select {
		case <-a.done:
			t.Fatalf("the Authorizer exited before health for %q was SERVING (%v):\n%s", service, a.waitErr, a.tail())
		default:
		}
		got, err := a.healthOf(t, service)
		if err == nil && got == healthpb.HealthCheckResponse_SERVING {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("health for %q was not SERVING within %s (last answer %s, error %v):\n%s",
				service, limit, got, err, a.tail())
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// decide calls Decide. When a decision comes back, its id is remembered, so a
// later scenario can wait for its row before it counts the log's rows.
func (a *authorizer) decide(t *testing.T, req *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), callWait)
	defer cancel()
	resp, err := a.client.Decide(ctx, req)
	if err == nil && uuidPattern.MatchString(resp.GetDecisionId()) {
		a.env.remember(resp.GetDecisionId())
	}
	return resp, err
}

// wantCode wants err to carry the gRPC status want, and stops the test otherwise.
func wantCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Fatalf("Decide returned %s, want %s: %v", got, want, err)
	}
}

// decisionID is resp's decision_id, which it wants to be a UUID.
func decisionID(t *testing.T, resp *authorizerpb.DecideResponse) string {
	t.Helper()
	id := resp.GetDecisionId()
	if !uuidPattern.MatchString(id) {
		t.Fatalf("decision_id is %q, want a UUID", id)
	}
	return id
}

// output is everything the binary has written, stdout then stderr.
func (a *authorizer) output() string {
	return a.stdout.String() + a.stderr.String()
}

// tail is the end of output, for failure messages.
func (a *authorizer) tail() string {
	out := a.output()
	if len(out) > 4000 {
		out = "..." + out[len(out)-4000:]
	}
	return out
}

// events are the JSON lines on stdout whose msg is msg, in order.
func (a *authorizer) events(msg string) []map[string]any {
	var found []map[string]any
	for line := range strings.Lines(a.stdout.String()) {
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

// waitForEvent waits up to logWait for a JSON line on stdout whose msg is msg and
// which match accepts. It returns the line, or nil.
func (a *authorizer) waitForEvent(msg string, match func(map[string]any) bool) map[string]any {
	deadline := time.Now().Add(logWait)
	for {
		for _, entry := range a.events(msg) {
			if match(entry) {
				return entry
			}
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// ran is how one run of the binary ended.
type ran struct {
	code   int
	stdout string
	stderr string
}

// runToExit runs the binary with exactly vars as its environment, so nothing in
// the developer's shell stands in for a value, and waits up to limit for it to
// exit. A binary still running then fails the test.
func runToExit(t *testing.T, limit time.Duration, vars map[string]string, args ...string) ran {
	t.Helper()
	path := authorizerBinary(t)
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = envList(vars)
	var stdout, stderr lockedBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("authorizer %s was still running after %s:\n%s%s",
			strings.Join(args, " "), limit, stdout.String(), stderr.String())
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return ran{stdout: stdout.String(), stderr: stderr.String()}
	case errors.As(err, &exitErr):
		return ran{code: exitErr.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
	default:
		t.Fatalf("run the Authorizer: %v", err)
		return ran{}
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

// freeAddr is a loopback address nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find a free port: %v", err)
	}
	defer ln.Close()
	return fmt.Sprintf("127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}
