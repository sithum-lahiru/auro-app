//go:build acceptance

package gatewayjwt

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// decisionWait is how long a decision row may take to show, as "the decision names
// the agent" allows. A scenario that wants no row waits as long.
const decisionWait = 5 * time.Second

// stack is design.md's end-to-end stack: Postgres, migrated and seeded with
// auro.seed_issuer set to the key server's issuer; the Authorizer, built from the
// checkout; the key server; the stub upstream; and the pinned gateway, running
// stackConfig with the three JWT variables at the key server. The gateway reaches
// the Authorizer as authorizer:9090, the address the shipped file names.
type stack struct {
	db         *dbtest.DB
	keys       *keyServer
	stub       *stub
	authorizer *container
	gateway    *gateway
}

func newStack(t *testing.T) *stack {
	t.Helper()
	st := &stack{keys: newKeyServer(t), stub: newStub(t)}
	image := authorizerImage(t)

	st.db = dbtest.New(t)
	setDatabaseSetting(t, st.db, "auro.seed_issuer", st.keys.issuer)
	st.db.Seed(t)
	// The login the local stack gives the Authorizer, in role auro_authorizer.
	password := randomHex(16)
	mustExec(t, st.db, "CREATE ROLE auro_authorizer_login LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer")

	st.authorizer = newContainer(t, "the Authorizer",
		"--add-host", "host.docker.internal:host-gateway",
		"--env-file", writeEnvFile(t, map[string]string{"DATABASE_URL": authorizerURL(t, st.db.URL, password)}),
		image)
	st.authorizer.start(t)
	st.waitHealthy(t)

	st.gateway = startGateway(t, gatewayRun{
		config: stackConfig(t, st.stub),
		env:    stackEnv(st.keys),
		hosts:  map[string]string{"authorizer": st.authorizer.ip(t)},
	})
	st.stub.reset()
	return st
}

// waitHealthy waits up to 30 s for /authorizer -healthcheck, which the local
// stack's healthcheck runs, to pass inside the container.
func (st *stack) waitHealthy(t *testing.T) {
	t.Helper()
	started := time.Now()
	for {
		st.authorizer.wantRunning(t, "starting")
		if r := docker(t, "exec", st.authorizer.id, "/authorizer", "-healthcheck"); !r.failed {
			return
		}
		if time.Since(started) > 30*time.Second {
			t.Fatalf("/authorizer -healthcheck didn't pass within 30 s:\n%s", tail(st.authorizer.logs()))
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// ready waits up to 20 s for the Authorizer to allow the say-hello request for
// model-x with a valid token, because it builds its rules from the seed when it
// starts, and every 5 s while it holds none (design.md, decision 10). Scenarios that
// need a decided answer call it first.
func (st *stack) ready(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp := st.gateway.chat(t, sayHello("model-x"), st.keys.valid(), nil)
		if resp.status == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 20 s the say-hello request for model-x with a valid token still answered %d, so the Authorizer never allowed it:\n%s\n%s",
				resp.status, resp.body, st.diagnose())
		}
		time.Sleep(time.Second)
	}
	st.stub.reset()
}

// lastSeq waits, for at most decisionWait, until decisions.decision stops growing,
// and returns its last seq, so the rows after it are the scenario's own.
func (st *stack) lastSeq(t *testing.T) int64 {
	t.Helper()
	deadline := time.Now().Add(decisionWait)
	last := maxSeq(t, st.db)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		seq := maxSeq(t, st.db)
		if seq == last {
			break
		}
		last = seq
	}
	return last
}

// waitForDecisions waits up to decisionWait for a row after seq, and returns the
// rows there are.
func (st *stack) waitForDecisions(t *testing.T, after int64) []decisionRow {
	t.Helper()
	deadline := time.Now().Add(decisionWait)
	for {
		rows := decisionsAfter(t, st.db, after)
		if len(rows) > 0 || time.Now().After(deadline) {
			return rows
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// wantNoNewDecision is "decisions.decision gains no row": none after seq for as
// long as a row may take to show.
func (st *stack) wantNoNewDecision(t *testing.T, after int64) {
	t.Helper()
	deadline := time.Now().Add(decisionWait)
	for time.Now().Before(deadline) {
		if rows := decisionsAfter(t, st.db, after); len(rows) > 0 {
			t.Errorf("decisions.decision gained %d rows, want none: %+v", len(rows), rows)
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// wantStatus reports, and returns false, when resp's status isn't want, with both
// logs to say why.
func (st *stack) wantStatus(t *testing.T, what string, resp reply, want int) bool {
	t.Helper()
	if resp.status == want {
		return true
	}
	t.Errorf("%s answered %d, want %d:\n%s\n%s", what, resp.status, want, resp.body, st.diagnose())
	return false
}

// wantRefusal wants HTTP 403 whose error body's error.code is code.
func (st *stack) wantRefusal(t *testing.T, what string, resp reply, code string) bool {
	t.Helper()
	if !st.wantStatus(t, what, resp, http.StatusForbidden) {
		return false
	}
	if got := errorField(resp.body, "code"); got != code {
		t.Errorf("%s answered error.code %v, want %s:\n%s", what, got, code, resp.body)
		return false
	}
	return true
}

// diagnose is the end of both logs, for failure messages.
func (st *stack) diagnose() string {
	return "gateway log:\n" + tail(st.gateway.logs()) + "\nAuthorizer log:\n" + tail(st.authorizer.logs())
}

// authorizerURL is dbtest's database as the Authorizer's container reaches it, for
// auro_authorizer_login. A database on this machine's loopback is reached through
// host.docker.internal.
func authorizerURL(t *testing.T, dbURL, password string) string {
	t.Helper()
	u, err := url.Parse(dbURL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword("auro_authorizer_login", password)
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		u.Host = net.JoinHostPort("host.docker.internal", u.Port())
	}
	return u.String()
}

// The Authorizer's image, built once per run from the checkout, as make up builds
// it, and removed when the run ends.
var (
	authorizerOnce sync.Once
	authorizerTag  string
	authorizerErr  error
)

func authorizerImage(t *testing.T) string {
	t.Helper()
	authorizerOnce.Do(func() {
		tag := "auro-authorizer:acceptance-" + randomHex(6)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		r, err := dockerCLI(ctx, nil, "build", "--file", authorizerDockerfile, "--tag", tag, ".")
		switch {
		case err != nil:
			authorizerErr = err
		case r.failed:
			authorizerErr = fmt.Errorf("docker build --file %s failed:\n%s", authorizerDockerfile, tail(r.output()))
		default:
			authorizerTag = tag
		}
	})
	if authorizerErr != nil {
		t.Fatalf("build the Authorizer: %v", authorizerErr)
	}
	return authorizerTag
}

func removeAuthorizerImage() {
	if authorizerTag != "" {
		detached("image", "rm", "--force", authorizerTag)
	}
}
