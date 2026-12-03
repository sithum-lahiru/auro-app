//go:build acceptance

package claudegateway

import (
	"context"
	"crypto"
	cryptorand "crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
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

// Where the stack's three shipped targets reach the stub, as path and model: AURO-7's
// paths for its providers with a baseUrl at the stub, AURO-7's model IDs for
// target-model-x (OpenAI) and target-model-y (Azure), and design.md decision 4's pin
// for target-model-c (Anthropic).
const (
	modelXTarget = "/v1/chat/completions gpt-4o-2024-11-20"
	modelYTarget = "/openai/v1/chat/completions gpt-4o"
	modelCTarget = "/v1/messages " + claudeModel
)

// decisionWait is how long a decision row may take to show, as AURO-8's "the
// decision names the agent" allows.
const decisionWait = 5 * time.Second

// The stub upstream.

// stub is the stub upstream: one server in this process for every provider. It
// answers /v1/messages in the shape of Anthropic's Messages API, and any path ending
// /chat/completions in the Chat Completions shape that OpenAI and Azure OpenAI
// share, and records every request it gets.
type stub struct {
	port string
	mu   sync.Mutex
	got  []upstreamRequest
}

// upstreamRequest is one request as the stub received it.
type upstreamRequest struct {
	path   string
	header http.Header
	body   map[string]any
}

// route is where the request went: its path and the model its body asks for.
func (r upstreamRequest) route() string { return r.path + " " + text(r.body["model"]) }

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

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.got = append(s.got, upstreamRequest{path: r.URL.Path, header: r.Header.Clone(), body: body})
	s.mu.Unlock()

	model := text(body["model"])
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":            "msg_northwind_1",
			"type":          "message",
			"role":          "assistant",
			"model":         model,
			"content":       []any{map[string]any{"type": "text", "text": stubReply}},
			"stop_reason":   "end_turn",
			"stop_sequence": nil,
			"usage":         map[string]any{"input_tokens": 12, "output_tokens": 9},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions"):
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "chatcmpl-northwind-1",
			"object":  "chat.completion",
			"created": 1764633600,
			"model":   model,
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": stubReply},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 9, "total_tokens": 21},
		})
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"the stub serves no such path"}}`)
	}
}

// requests is what the stub has received since it was last reset, in order.
func (s *stub) requests() []upstreamRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

func (s *stub) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = nil
}

// wantNone is "the stub upstream receives no request".
func (s *stub) wantNone(t *testing.T, what string) {
	t.Helper()
	if got := s.requests(); len(got) != 0 {
		t.Errorf("for %s the stub received %q, want no request", what, describe(got))
	}
}

// describe is each request's route.
func describe(requests []upstreamRequest) []string {
	out := make([]string, 0, len(requests))
	for _, r := range requests {
		out = append(out, r.route())
	}
	return out
}

// The key server.

var b64 = base64.RawURLEncoding

// keyServer is AURO-8's key server: an issuer of the test's own, apart from the stub
// upstream. It serves its key set where a container reaches this process, and signs
// the test's tokens.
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
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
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
// signed with the key in the set. It carries no sid, so it names no person.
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
// host.docker.internal, mapped to host-gateway. On Linux that is the default
// bridge's gateway address, which is one of this host's own, so only containers
// reach it. Docker Desktop instead forwards host.docker.internal to this machine's
// loopback, and the bridge's address isn't local there, so that listen fails and
// loopback is used.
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

// stack is AURO-8's end-to-end stack: Postgres, migrated and seeded with
// auro.seed_issuer set to the key server's issuer; the Authorizer, built from the
// checkout; the key server; the stub upstream; and the pinned gateway, running
// stackConfig with the three JWT values at the key server and the laptop's claim
// names. The gateway reaches the Authorizer as authorizer:9090, the address the
// shipped file names.
type stack struct {
	db         *dbtest.DB
	keys       *keyServer
	stub       *stub
	authorizer *container
	gateway    *gateway

	// intakeAgent is the azp of the intake agent's tokens: the subject the seed gives
	// the principal keyed intake-agent under the key server's issuer.
	intakeAgent string
}

func newStack(t *testing.T) *stack {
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

	st.authorizer = startAuthorizer(t, image, laptop.service(t, "authorizer"), authorizerURL(t, st.db.URL, login, password))
	st.waitHealthy(t)

	config := stackConfig(t, st.stub)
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
// user, working directory, bind mounts, entrypoint and command, as docker compose
// config prints them.
func startAuthorizer(t *testing.T, image string, service map[string]any, databaseURL string) *container {
	t.Helper()
	env := environment(service)
	env["DATABASE_URL"] = databaseURL
	args := []string{
		"--add-host", "host.docker.internal:host-gateway",
		"--env-file", writeEnvFile(t, env),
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

// waitHealthy waits up to 30 s for /authorizer -healthcheck, which the local stack's
// healthcheck runs, to pass inside the container.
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
// starts, as AURO-8's scenarios wait. Then it clears what the stub has received.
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
// the login. A database on this machine's loopback is reached through
// host.docker.internal.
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

// The Authorizer's image, built once per run from the checkout, as the local stack
// builds it, and removed by TestMain when the run ends.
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
// extra's headers added.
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

// sayHello is a Chat Completions body with one user message, for model.
func sayHello(model string) map[string]any {
	return map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": "Say hello to the Northwind Housing Agency."}},
	}
}

// stackConfig is the end-to-end stack's gateway config: a copy of the shipped
// config.yaml with AURO-7's stubbed provider changes, all in llm.providers. Each
// provider gets a baseUrl at the stub, ending /v1 for OpenAI and Anthropic and with
// no path for Azure. The azure provider gets a static key in defaults.auth, because
// a baseUrl drops Azure's default credential. And a fourth provider, local, is
// added at the stub ending /v1, as the laptop file's is. Everything else, the caller
// check, extAuthz, the models and the virtual models, is the shipped file's.
func stackConfig(t *testing.T, s *stub) []byte {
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
// Pool, the container's superuser, as the seed's other tests do. Tables and columns
// are AURO-67's contract.sql, every name is qualified, and every id is read as text.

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

// queryStrings is the one text column a query returns, row by row.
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
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{db}.Sanitize()+` SET `+name+` = `+sqlLiteral(value))
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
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
	entryPoint string
	result     string
	actorID    string
	resourceID string
	routedToID string
}

// maxSeq is the last seq in decisions.decision, or 0. A row written later has a
// higher one, because seq comes from decisions.decision_seq.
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
		SELECT seq, entry_point::text, result::text, actor_id::text,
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
		if err := rows.Scan(&r.seq, &r.entryPoint, &r.result, &r.actorID, &r.resourceID, &r.routedToID); err != nil {
			t.Fatalf("read a decisions.decision row: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read decisions.decision: %v", err)
	}
	return out
}
