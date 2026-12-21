//go:build acceptance

package resolvedmodel

import (
	"context"
	"crypto"
	cryptorand "crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// decisionWait is how long a decision row may take to show, as AURO-8's "the
// decision names the agent" allows.
const decisionWait = 5 * time.Second

// authorizerPort is the Authorizer's one gRPC port, which serves ext_authz and,
// with this change, OTLP's LogsService (design.md, "Context").
const authorizerPort = "9090"

// The stub upstream.

// answer is how the stub answers: the model its response names, and the reply's
// text. An empty model leaves the model field out of the response altogether.
type answer struct {
	model string
	reply string
}

// stub is the stub upstream: one server in this process for every provider. It
// answers /v1/messages in the shape of Anthropic's Messages API, and any path ending
// /chat/completions in the Chat Completions shape that OpenAI and Azure OpenAI
// share, streamed when the request asks for it. Until a scenario sets an answer, the
// response names the model the request asked for.
type stub struct {
	port   string
	mu     sync.Mutex
	got    []upstreamRequest
	answer *answer
}

// upstreamRequest is one request as the stub received it.
type upstreamRequest struct {
	path   string
	header http.Header
	body   map[string]any
}

func newStub(t *testing.T) *stub {
	t.Helper()
	ln := hostListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("read the stub's port: %v", err)
	}
	s := &stub{port: port}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	// HTTP/1.1, or HTTP/2 with prior knowledge, whichever the gateway speaks.
	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return s
}

// url is where a gateway container reaches the stub.
func (s *stub) url() string { return "http://host.docker.internal:" + s.port }

// answerWith makes every later response name model, which "" leaves out, and say
// reply.
func (s *stub) answerWith(model, reply string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer = &answer{model: model, reply: reply}
}

// reset clears what the stub has received, and goes back to naming the model each
// request asked for.
func (s *stub) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = nil
	s.answer = nil
}

// requests is what the stub has received since it was last reset, in order.
func (s *stub) requests() []upstreamRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.got = append(s.got, upstreamRequest{path: r.URL.Path, header: r.Header.Clone(), body: body})
	a := answer{model: text(body["model"]), reply: stubReply}
	if s.answer != nil {
		a = *s.answer
	}
	s.mu.Unlock()

	streamed := body["stream"] == true
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages" && streamed:
		messagesStream(w, a)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
		writeJSON(w, withModel(map[string]any{
			"id":            "msg_northwind_1",
			"type":          "message",
			"role":          "assistant",
			"content":       []any{map[string]any{"type": "text", "text": a.reply}},
			"stop_reason":   "end_turn",
			"stop_sequence": nil,
			"usage":         map[string]any{"input_tokens": 12, "output_tokens": 9},
		}, a.model))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions") && streamed:
		chatStream(w, a)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions"):
		writeJSON(w, withModel(map[string]any{
			"id":      "chatcmpl-northwind-1",
			"object":  "chat.completion",
			"created": 1764633600,
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": a.reply},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 9, "total_tokens": 21},
		}, a.model))
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"the stub serves no such path"}}`)
	}
}

// withModel sets m's model, unless model is "".
func withModel(m map[string]any, model string) map[string]any {
	if model != "" {
		m["model"] = model
	}
	return m
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// chatStream is a streamed Chat Completions reply: a chunk with the role, one with
// the reply, one with the finish reason, one with usage, then [DONE]. Every chunk
// names the answer's model.
func chatStream(w http.ResponseWriter, a answer) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher := http.NewResponseController(w)
	chunk := func(choices []any, usage any) map[string]any {
		c := withModel(map[string]any{
			"id":      "chatcmpl-northwind-2",
			"object":  "chat.completion.chunk",
			"created": 1764633600,
			"choices": choices,
		}, a.model)
		if usage != nil {
			c["usage"] = usage
		}
		return c
	}
	chunks := []map[string]any{
		chunk([]any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": ""}, "finish_reason": nil}}, nil),
		chunk([]any{map[string]any{"index": 0, "delta": map[string]any{"content": a.reply}, "finish_reason": nil}}, nil),
		chunk([]any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}, nil),
		chunk([]any{}, map[string]any{"prompt_tokens": 12, "completion_tokens": 9, "total_tokens": 21}),
	}
	for _, c := range chunks {
		data, _ := json.Marshal(c)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		_ = flusher.Flush()
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	_ = flusher.Flush()
}

// messagesStream is a streamed Messages reply, event by event, naming the answer's
// model in message_start.
func messagesStream(w http.ResponseWriter, a answer) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher := http.NewResponseController(w)
	message := withModel(map[string]any{
		"id":            "msg_northwind_2",
		"type":          "message",
		"role":          "assistant",
		"content":       []any{},
		"stop_reason":   nil,
		"stop_sequence": nil,
		"usage":         map[string]any{"input_tokens": 12, "output_tokens": 1},
	}, a.model)
	events := []struct {
		name string
		data map[string]any
	}{
		{"message_start", map[string]any{"type": "message_start", "message": message}},
		{"content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}}},
		{"content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": a.reply}}},
		{"content_block_stop", map[string]any{"type": "content_block_stop", "index": 0}},
		{"message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 9}}},
		{"message_stop", map[string]any{"type": "message_stop"}},
	}
	for _, event := range events {
		data, _ := json.Marshal(event.data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.name, data)
		_ = flusher.Flush()
	}
}

// The key server.

var b64 = base64.RawURLEncoding

// keyServer is AURO-8's key server: an issuer of the test's own. It serves its key
// set where a container reaches this process, and signs the test's tokens.
type keyServer struct {
	issuer  string
	jwksURL string
	kid     string
	key     *rsa.PrivateKey
}

func newKeyServer(t *testing.T) *keyServer {
	t.Helper()
	ln := hostListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("read the key server's port: %v", err)
	}
	key, err := rsa.GenerateKey(cryptorand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	k := &keyServer{
		issuer: "http://host.docker.internal:" + port + "/realms/auro",
		kid:    "northwind-" + randomHex(4),
		key:    key,
	}
	k.jwksURL = k.issuer + "/protocol/openid-connect/certs"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /realms/auro/protocol/openid-connect/certs", k.serveKeys)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return k
}

func (k *keyServer) serveKeys(w http.ResponseWriter, _ *http.Request) {
	pub := k.key.PublicKey
	writeJSON(w, map[string]any{"keys": []any{map[string]any{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": k.kid,
		"n":   b64.EncodeToString(pub.N.Bytes()),
		"e":   b64.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// token is AURO-8's valid token for an agent: the key server's issuer, the
// gateway's audience, the agent's client as azp, a sub, and an exp an hour ahead,
// signed with the key in the set.
func (k *keyServer) token(azp string) string {
	now := time.Now()
	header := map[string]any{"typ": "JWT", "alg": "RS256", "kid": k.kid}
	claims := map[string]any{
		"iss": k.issuer,
		"aud": gatewayAudience,
		"azp": azp,
		"sub": subjectCanary,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
	}
	input := segment(header) + "." + segment(claims)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(cryptorand.Reader, k.key, crypto.SHA256, digest[:])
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

// hostListener listens where a container reaches this process as
// host.docker.internal, mapped to host-gateway: the default bridge's gateway
// address on Linux, and loopback on Docker Desktop, where that listen fails.
func hostListener(t *testing.T) net.Listener {
	t.Helper()
	bridge := docker(t, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}} {{end}}")
	if !bridge.failed {
		for _, addr := range strings.Fields(bridge.stdout) {
			if ip := net.ParseIP(addr); ip == nil || ip.To4() == nil {
				continue
			}
			if ln, err := net.Listen("tcp", net.JoinHostPort(addr, "0")); err == nil {
				return ln
			}
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen where containers reach this process: %v", err)
	}
	return ln
}

// The stack.

// stackOptions are how a scenario's stack differs from the end-to-end stack.
type stackOptions struct {
	// reports changes the gateway config's frontendPolicies.logging mapping, which
	// holds the otlp block. Nil leaves the shipped file's as it is.
	reports func(t *testing.T, logging map[string]any)
	// publishAuthorizer publishes the Authorizer's gRPC port on this machine's
	// loopback, so the test can call it directly.
	publishAuthorizer bool
}

// withoutReports takes the otlp block out, so the gateway sends the Authorizer no
// report and the only ones it gets are the test's.
func withoutReports(_ *testing.T, logging map[string]any) {
	delete(logging, "otlp")
}

// reportsTo swaps the otlp block's target for host, a host:port, and leaves the
// rest of the block as shipped.
func reportsTo(host string) func(t *testing.T, logging map[string]any) {
	return func(t *testing.T, logging map[string]any) {
		t.Helper()
		otlp, ok := logging["otlp"].(map[string]any)
		if !ok {
			t.Fatalf("%s has no frontendPolicies.logging.otlp mapping to swap the target of", shippedConfig)
		}
		for _, target := range []string{"host", "service", "backend"} {
			delete(otlp, target)
		}
		otlp["host"] = host
	}
}

// stack is AURO-8's end-to-end stack: Postgres, migrated and seeded with
// auro.seed_issuer set to the key server's issuer; the Authorizer, built from the
// checkout; the key server; the stub upstream; and the pinned gateway, running
// stackConfig with the three JWT values at the key server and the laptop's claim
// names. The gateway reaches the Authorizer as authorizer.
type stack struct {
	db         *dbtest.DB
	keys       *keyServer
	stub       *stub
	authorizer *container
	gateway    *gateway

	// intakeAgent is the azp of the intake agent's tokens.
	intakeAgent string
}

func newStack(t *testing.T, opts stackOptions) *stack {
	t.Helper()
	st := &stack{keys: newKeyServer(t), stub: newStub(t)}
	image := authorizerImage(t)
	laptop := loadCompose(t, laptopEnvExample, laptopCompose)

	st.db = dbtest.New(t)
	setDatabaseSetting(t, st.db, "auro.seed_issuer", st.keys.issuer)
	st.db.Seed(t)
	st.intakeAgent = intakeAgentSubject(t, st.db, st.keys.issuer)

	// A login in role auro_authorizer, as the local stack gives the Authorizer.
	login := "acceptance_authorizer_" + randomHex(4)
	password := randomHex(16)
	mustExec(t, st.db, "CREATE ROLE "+login+" LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer")

	st.authorizer = startAuthorizer(t, image, laptop.service(t, "authorizer"),
		authorizerURL(t, st.db.URL, login, password), opts.publishAuthorizer)
	st.waitHealthy(t)

	config := stackConfig(t, st.stub, opts.reports)
	st.gateway = startGateway(t, gatewayRun{
		config: config,
		env:    gatewayEnv(t, config, st.keys, environment(laptop.service(t, "agentgateway"))),
		hosts:  map[string]string{"authorizer": st.authorizer.ip(t)},
	})
	st.ready(t)
	return st
}

// token is a valid token for the intake agent.
func (st *stack) token() string { return st.keys.token(st.intakeAgent) }

// startAuthorizer runs the image as the local stack's authorizer service runs it: the
// service's environment with DATABASE_URL pointed at the test's database, and its
// user, working directory, bind mounts, entrypoint and command.
func startAuthorizer(t *testing.T, image string, service map[string]any, databaseURL string, publish bool) *container {
	t.Helper()
	env := environment(service)
	env["DATABASE_URL"] = databaseURL
	args := []string{
		"--add-host", "host.docker.internal:host-gateway",
		"--env-file", writeEnvFile(t, env),
	}
	if publish {
		args = append(args, "--publish", "127.0.0.1::"+authorizerPort)
	}
	if user := text(service["user"]); user != "" {
		args = append(args, "--user", user)
	}
	if dir := text(service["working_dir"]); dir != "" {
		args = append(args, "--workdir", dir)
	}
	for _, volume := range list(service["volumes"]) {
		if text(dig(volume, "type")) != "bind" {
			continue
		}
		mount := text(dig(volume, "source")) + ":" + text(dig(volume, "target"))
		if dig(volume, "read_only") == true {
			mount += ":ro"
		}
		args = append(args, "--volume", mount)
	}
	var command []string
	if entrypoint := stringList(service["entrypoint"]); len(entrypoint) > 0 {
		args = append(args, "--entrypoint", entrypoint[0])
		command = append(command, entrypoint[1:]...)
	}
	command = append(command, stringList(service["command"])...)
	args = append(args, image)
	args = append(args, command...)

	c := newContainer(t, "the Authorizer", args...)
	c.start(t)
	return c
}

// waitHealthy waits up to 30 s for /authorizer -healthcheck to pass inside the
// container.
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
// model-x with a valid token, then waits for the log to settle and clears the stub.
func (st *stack) ready(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp := st.gateway.chat(t, sayHello("model-x"), st.token(), nil)
		if resp.status == http.StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 20 s the say-hello request for model-x with a valid token still answered %d, so the Authorizer never allowed it:\n%s\n%s",
				resp.status, resp.body, st.diagnose())
		}
		time.Sleep(time.Second)
	}
	st.lastSeq(t)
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

// call sends the gateway one Chat Completions request and returns its answer and
// the one decisions.decision row it wrote, waiting up to decisionWait for it.
func (st *stack) call(t *testing.T, what string, body map[string]any, token string, header http.Header) (reply, decisionRow) {
	t.Helper()
	before := st.lastSeq(t)
	resp := st.gateway.chat(t, body, token, header)
	deadline := time.Now().Add(decisionWait)
	var rows []decisionRow
	for {
		rows = decisionsAfter(t, st.db, before)
		if len(rows) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(rows) != 1 {
		t.Fatalf("%s left %d decisions.decision rows within %s, want one: %+v\nit answered %d:\n%s\n%s",
			what, len(rows), decisionWait, rows, resp.status, resp.body, st.diagnose())
	}
	return resp, rows[0]
}

// allowedDecision is the id of a gateway decision the Authorizer allowed: the
// say-hello call for model-x with a valid token.
func (st *stack) allowedDecision(t *testing.T) string {
	t.Helper()
	resp, row := st.call(t, "the say-hello request for model-x with a valid token", sayHello("model-x"), st.token(), nil)
	if resp.status != http.StatusOK || row.entryPoint != "gateway" || row.result != "allow" {
		t.Fatalf("setup: the say-hello request for model-x answered %d and left a %s decision on %s, want 200 and a gateway allow:\n%s",
			resp.status, row.result, row.entryPoint, resp.body)
	}
	return row.id
}

// deniedDecision is the id of a gateway decision with result deny: the say-hello
// call for model-x with a valid token whose azp is unknown-agent.
func (st *stack) deniedDecision(t *testing.T) string {
	t.Helper()
	resp, row := st.call(t, "the say-hello request with unknown-agent's token", sayHello("model-x"), st.keys.token("unknown-agent"), nil)
	if resp.status != http.StatusForbidden || row.entryPoint != "gateway" || row.result != "deny" {
		t.Fatalf("setup: the say-hello request with unknown-agent's token answered %d and left a %s decision on %s, want 403 and a gateway deny:\n%s",
			resp.status, row.result, row.entryPoint, resp.body)
	}
	return row.id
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

// diagnose is the end of both logs, for failure messages.
func (st *stack) diagnose() string {
	return "gateway log:\n" + tail(st.gateway.logs()) + "\nAuthorizer log:\n" + tail(st.authorizer.logs())
}

// authorizerURL is dbtest's database as the Authorizer's container reaches it, for
// the login.
func authorizerURL(t *testing.T, dbURL, login, password string) string {
	t.Helper()
	u, err := url.Parse(dbURL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(login, password)
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		u.Host = net.JoinHostPort("host.docker.internal", u.Port())
	}
	return u.String()
}

// The Authorizer's image, built once per run from the checkout, and removed by
// TestMain when the run ends.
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
		r, err := dockerCLI(ctx, "build", "--label", testLabel, "--file", authorizerDockerfile, "--tag", tag, ".")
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

// The gateway.

// gateway is one agentgateway container, on the pinned image, published on a free
// port of 127.0.0.1.
type gateway struct {
	*container
	base string // http://127.0.0.1:<port>
}

// gatewayRun is how a gateway runs: the config copied to /config.yaml, the
// container's whole environment beyond the image's own, and names it reaches other
// containers by, with their addresses.
type gatewayRun struct {
	config []byte
	env    map[string]string
	hosts  map[string]string
}

// startGateway starts a gateway and waits until it answers HTTP.
func startGateway(t *testing.T, run gatewayRun) *gateway {
	t.Helper()
	args := []string{"--publish", "127.0.0.1::4000", "--add-host", "host.docker.internal:host-gateway"}
	for _, name := range slices.Sorted(maps.Keys(run.hosts)) {
		args = append(args, "--add-host", name+":"+run.hosts[name])
	}
	args = append(args, "--env-file", writeEnvFile(t, run.env), pinnedImage(t, "agentgateway"), "-f", "/config.yaml")
	g := &gateway{container: newContainer(t, "the gateway", args...)}
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, run.config)
	g.copyIn(t, path, "/config.yaml")
	g.start(t)
	g.waitServing(t)
	return g
}

// waitServing waits up to 30 s for the gateway to answer any HTTP status on
// GET /v1/models with no token.
func (g *gateway) waitServing(t *testing.T) {
	t.Helper()
	g.base = "http://" + g.published(t, "4000/tcp")
	started := time.Now()
	for {
		if _, err := send(pollClient, http.MethodGet, g.base+"/v1/models", nil, nil); err == nil {
			return
		}
		g.wantRunning(t, "starting")
		if time.Since(started) > 30*time.Second {
			t.Fatalf("the gateway didn't answer HTTP within 30 s:\n%s", tail(g.logs()))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// chat posts body to /v1/chat/completions with token as its bearer token, and
// extra's headers added, and reads the answer to its end.
func (g *gateway) chat(t *testing.T, body map[string]any, token string, extra http.Header) reply {
	t.Helper()
	header := http.Header{}
	for name, values := range extra {
		for _, value := range values {
			header.Add(name, value)
		}
	}
	header.Set("Authorization", "Bearer "+token)
	resp, err := send(client, http.MethodPost, g.base+"/v1/chat/completions", body, header)
	if err != nil {
		t.Fatalf("POST /v1/chat/completions: %v\ngateway log:\n%s", err, tail(g.logs()))
	}
	return resp
}

// sayHello is the say-hello request: a Chat Completions body with one user message,
// for model.
func sayHello(model string) map[string]any {
	return prompt(model, "Say hello to the Northwind Housing Agency.")
}

// prompt is a Chat Completions body with one user message, content, for model.
func prompt(model, content string) map[string]any {
	return map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": content}},
	}
}

// streamed is body with "stream": true.
func streamed(body map[string]any) map[string]any {
	out := maps.Clone(body)
	out["stream"] = true
	return out
}

// streamEvents are the data of each server-sent event in body, in order.
func streamEvents(body []byte) []string {
	var events []string
	for line := range strings.Lines(string(body)) {
		if data, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:"); ok {
			events = append(events, strings.TrimSpace(data))
		}
	}
	return events
}

// stackConfig is the end-to-end stack's gateway config: a copy of the shipped
// config.yaml with AURO-7's stubbed provider changes, all in llm.providers, and the
// scenario's change to frontendPolicies.logging, if any.
func stackConfig(t *testing.T, s *stub, reports func(t *testing.T, logging map[string]any)) []byte {
	t.Helper()
	doc := parseYAML(t, shippedConfig)
	llm, ok := doc["llm"].(map[string]any)
	if !ok {
		t.Fatalf("%s has no llm mapping", shippedConfig)
	}
	declared := list(llm["providers"])
	if len(declared) == 0 {
		t.Fatalf("%s declares no llm.providers", shippedConfig)
	}
	for _, entry := range declared {
		p, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("an entry of %s's llm.providers isn't a mapping: %v", shippedConfig, entry)
		}
		params, ok := p["params"].(map[string]any)
		if !ok {
			params = map[string]any{}
			p["params"] = params
		}
		switch p["provider"] {
		case "openAI", "anthropic":
			params["baseUrl"] = s.url() + "/v1"
		case "azure":
			params["baseUrl"] = s.url()
			defaults, ok := p["defaults"].(map[string]any)
			if !ok {
				defaults = map[string]any{}
				p["defaults"] = defaults
			}
			defaults["auth"] = map[string]any{"key": azureKey}
		default:
			t.Fatalf("%s declares provider %v of kind %v; the stubbed gateway knows openAI, anthropic and azure",
				shippedConfig, p["name"], p["provider"])
		}
	}
	llm["providers"] = append(declared, map[string]any{
		"name":     "local",
		"provider": "ollama",
		"params":   map[string]any{"baseUrl": s.url() + "/v1"},
	})
	if reports != nil {
		logging, ok := dig(doc, "frontendPolicies", "logging").(map[string]any)
		if !ok {
			t.Fatalf("%s has no frontendPolicies.logging mapping", shippedConfig)
		}
		reports(t, logging)
	}
	return marshalYAML(t, doc)
}

// variable finds each ${NAME} the gateway expands in its config.
var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)`)

// gatewayEnv is the gateway's environment: a value for each variable config names,
// and a session key. The stack sets the three JWT values at the key server, the
// laptop's claim names, azp, sub and sid, and the test's own provider keys. Any
// other variable takes the local stack's value, or coolify.env.example's.
func gatewayEnv(t *testing.T, config []byte, k *keyServer, laptopGateway map[string]string) map[string]string {
	t.Helper()
	fixed := map[string]string{
		"AGENTGATEWAY_JWT_ISSUER":       k.issuer,
		"AGENTGATEWAY_JWT_AUDIENCE":     gatewayAudience,
		"AGENTGATEWAY_JWKS_URL":         k.jwksURL,
		"AGENTGATEWAY_AGENT_CLAIM":      "azp",
		"AGENTGATEWAY_PERSON_CLAIM":     "sub",
		"AGENTGATEWAY_DELEGATION_CLAIM": "sid",
		"OPENAI_API_KEY":                openAIKey,
		"ANTHROPIC_API_KEY":             anthropicKey,
		"AZURE_OPENAI_RESOURCE":         "northwind-housing-test",
	}
	dae := envExample(t, coolifyEnvExample)
	env := map[string]string{"SESSION_KEY": sessionKey}
	for _, match := range variable.FindAllSubmatch(config, -1) {
		name := string(match[1])
		switch {
		case fixed[name] != "":
			env[name] = fixed[name]
		case laptopGateway[name] != "":
			env[name] = laptopGateway[name]
		case dae[name] != "":
			env[name] = dae[name]
		default:
			t.Fatalf("%s names ${%s}, and neither the local stack nor %s gives it a value", shippedConfig, name, coolifyEnvExample)
		}
	}
	return env
}

// The database. The tests arrange and read state with plain SQL through dbtest's
// Pool, the container's superuser. Every name is qualified, and every id is read as
// text.

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return s
}

func queryStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return values
}

// setDatabaseSetting sets a custom setting, such as auro.seed_issuer, on the
// database, so the seed's next connection reads it.
func setDatabaseSetting(t *testing.T, d *dbtest.DB, name, value string) {
	t.Helper()
	db := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{db}.Sanitize()+` SET `+name+` = '`+strings.ReplaceAll(value, "'", "''")+`'`)
}

// resourceID is the id of the resource keyed key.
func resourceID(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	return queryString(t, d, `SELECT id::text FROM registry.resource WHERE key = $1`, key)
}

// intakeAgentSubject is the subject of the intake agent's one identity under issuer.
func intakeAgentSubject(t *testing.T, d *dbtest.DB, issuer string) string {
	t.Helper()
	subjects := queryStrings(t, d, `
		SELECT i.subject
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = 'intake-agent' AND i.issuer = $1`, issuer)
	if len(subjects) != 1 {
		t.Fatalf("the seed gives intake-agent %d identities under %s, want one: %q", len(subjects), issuer, subjects)
	}
	return subjects[0]
}

// decisionRow is what the scenarios read from a decisions.decision row. A null id
// reads as "".
type decisionRow struct {
	seq        int64
	id         string
	entryPoint string
	result     string
	resourceID string
	routedToID string
}

// maxSeq is the last seq in decisions.decision, or 0.
func maxSeq(t *testing.T, d *dbtest.DB) int64 {
	t.Helper()
	var seq int64
	if err := d.Pool.QueryRow(t.Context(), `SELECT coalesce(max(seq), 0) FROM decisions.decision`).Scan(&seq); err != nil {
		t.Fatalf("read decisions.decision's last seq: %v", err)
	}
	return seq
}

// decisionsAfter are the rows of decisions.decision whose seq is above after, in
// order.
func decisionsAfter(t *testing.T, d *dbtest.DB, after int64) []decisionRow {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT seq, id::text, entry_point::text, result::text,
		       coalesce(resource_id::text, ''), coalesce(routed_to_id::text, '')
		FROM decisions.decision
		WHERE seq > $1
		ORDER BY seq`, after)
	if err != nil {
		t.Fatalf("read decisions.decision: %v", err)
	}
	defer rows.Close()
	var out []decisionRow
	for rows.Next() {
		var r decisionRow
		if err := rows.Scan(&r.seq, &r.id, &r.entryPoint, &r.result, &r.resourceID, &r.routedToID); err != nil {
			t.Fatalf("read a decisions.decision row: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read decisions.decision: %v", err)
	}
	return out
}

// modelResponse is one decisions.model_response row. A null model reads as nil.
type modelResponse struct {
	decisionID string
	modelID    string
	requested  *string
	resolved   *string
	columns    string // the whole row as JSON
}

// modelResponses are decisions.model_response's rows for decisionID.
func modelResponses(t *testing.T, d *dbtest.DB, decisionID string) []modelResponse {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT r.decision_id::text, r.model_id::text, r.requested_model, r.resolved_model, to_jsonb(r)::text
		FROM decisions.model_response r
		WHERE r.decision_id = $1::uuid`, decisionID)
	if err != nil {
		t.Fatalf("read decisions.model_response: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (modelResponse, error) {
		var m modelResponse
		err := r.Scan(&m.decisionID, &m.modelID, &m.requested, &m.resolved, &m.columns)
		return m, err
	})
	if err != nil {
		t.Fatalf("read decisions.model_response: %v", err)
	}
	return out
}

// modelResponseCount is how many rows decisions.model_response holds.
func modelResponseCount(t *testing.T, d *dbtest.DB) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM decisions.model_response`).Scan(&n); err != nil {
		t.Fatalf("count decisions.model_response's rows: %v", err)
	}
	return n
}

// errNoRow is waitForResponse's answer when no row came.
var errNoRow = errors.New("no row")

// waitForResponse waits up to reportWait for decisions.model_response to hold a row
// for decisionID, and wants exactly one.
func (st *stack) waitForResponse(t *testing.T, what, decisionID string) (modelResponse, error) {
	t.Helper()
	deadline := time.Now().Add(reportWait)
	for {
		rows := modelResponses(t, st.db, decisionID)
		switch {
		case len(rows) == 1:
			return rows[0], nil
		case len(rows) > 1:
			t.Fatalf("decisions.model_response holds %d rows for %s's decision %s, want exactly one", len(rows), what, decisionID)
		case time.Now().After(deadline):
			return modelResponse{}, errNoRow
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// mustResponse is waitForResponse, and fails the test when no row came.
func (st *stack) mustResponse(t *testing.T, what, decisionID string) modelResponse {
	t.Helper()
	row, err := st.waitForResponse(t, what, decisionID)
	if err != nil {
		t.Fatalf("within %s decisions.model_response held no row for %s's decision %s, want exactly one\n%s",
			reportWait, what, decisionID, st.diagnose())
	}
	return row
}

// show is a nullable model id for failure messages.
func show(s *string) string {
	if s == nil {
		return "null"
	}
	return fmt.Sprintf("%q", *s)
}

// wantModel wants a nullable model id to be want.
func wantModel(t *testing.T, column string, got *string, want string) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("the row's %s is %s, want %q", column, show(got), want)
	}
}
