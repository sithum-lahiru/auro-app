//go:build acceptance

package gatewayjwt

import (
	"maps"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// gateway is one agentgateway container, on the pinned image, published on a free
// port of 127.0.0.1.
type gateway struct {
	*container
	base string // http://127.0.0.1:<port>

	// sensitive is every value, by what it is, that no log line may hold. tokens
	// are the bearer tokens it was sent, which no log line may hold either.
	sensitive map[string]string
	tokens    []string
	checked   bool // the log has been checked, so the cleanup needn't
}

// gatewayRun is how a gateway runs: the config copied to /config.yaml, the
// container's whole environment beyond the image's own, and names it reaches other
// containers by, with their addresses.
type gatewayRun struct {
	config []byte
	env    map[string]string
	hosts  map[string]string
}

// startGateway starts a gateway and waits until it answers HTTP. When the test
// ends, its log is checked for the subject's and the oid's canaries, every token it
// was sent, and a jwt.sub or jwt.oid field, so every gateway these tests run is a
// case of "what the log holds".
func startGateway(t *testing.T, run gatewayRun) *gateway {
	t.Helper()
	args := []string{"--publish", "127.0.0.1::4000", "--add-host", "host.docker.internal:host-gateway"}
	for _, name := range slices.Sorted(maps.Keys(run.hosts)) {
		args = append(args, "--add-host", name+":"+run.hosts[name])
	}
	args = append(args, "--env-file", writeEnvFile(t, run.env), pinnedImage(t, "agentgateway"), "-f", "/config.yaml")
	g := &gateway{
		container: newContainer(t, "the gateway", args...),
		sensitive: map[string]string{
			"the subject's canary": subjectCanary,
			"the oid's canary":     oidCanary,
		},
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, path, run.config)
	g.copyIn(t, path, "/config.yaml")
	// Registered after newContainer's removal, so it runs first, while the container is there.
	t.Cleanup(func() {
		if g.checked {
			return
		}
		time.Sleep(time.Second) // for the last request's log line
		g.wantNothingSensitive(t)
	})
	g.start(t)
	g.waitServing(t)
	return g
}

// waitServing waits up to 30 s for the gateway to answer any HTTP status on
// GET /v1/models with no token. It loads its key set before it serves (design.md,
// decision 2), so one that answers has its keys.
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

// call sends one request, with token as its bearer token when it isn't empty, and
// extra's headers added.
func (g *gateway) call(t *testing.T, method, path string, body any, token string, extra http.Header) reply {
	t.Helper()
	header := http.Header{}
	for name, values := range extra {
		for _, value := range values {
			header.Add(name, value)
		}
	}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
		if !slices.Contains(g.tokens, token) {
			g.tokens = append(g.tokens, token)
		}
	}
	resp, err := send(client, method, g.base+path, body, header)
	if err != nil {
		t.Fatalf("%s %s: %v\ngateway log:\n%s", method, path, err, tail(g.logs()))
	}
	return resp
}

// chat posts body to /v1/chat/completions.
func (g *gateway) chat(t *testing.T, body map[string]any, token string, extra http.Header) reply {
	t.Helper()
	return g.call(t, http.MethodPost, "/v1/chat/completions", body, token, extra)
}

// models sends GET /v1/models.
func (g *gateway) models(t *testing.T, token string) reply {
	t.Helper()
	return g.call(t, http.MethodGet, "/v1/models", nil, token, nil)
}

// wantStatus reports, and returns false, when resp's status isn't want, with the
// gateway's log to say why.
func (g *gateway) wantStatus(t *testing.T, what string, resp reply, want int) bool {
	t.Helper()
	if resp.status == want {
		return true
	}
	t.Errorf("%s answered %d, want %d:\n%s\ngateway log:\n%s", what, resp.status, want, resp.body, tail(g.logs()))
	return false
}

// wantNothingSensitive fails the test if the gateway's log holds a sensitive value,
// the text of any token it was sent, or a jwt.sub or jwt.oid field.
func (g *gateway) wantNothingSensitive(t *testing.T) {
	t.Helper()
	g.checked = true
	logs := g.logs()
	for _, what := range slices.Sorted(maps.Keys(g.sensitive)) {
		if value := g.sensitive[what]; value != "" && strings.Contains(logs, value) {
			t.Errorf("gateway %.12s logged %s", g.id, what)
		}
	}
	for i, token := range g.tokens {
		if strings.Contains(logs, token) {
			t.Errorf("gateway %.12s logged the text of token %d of the %d it was sent", g.id, i+1, len(g.tokens))
		}
	}
	for _, field := range personFields {
		pattern := fieldPattern(field)
		for line := range strings.Lines(logs) {
			if pattern.MatchString(line) {
				t.Errorf("gateway %.12s logged a %s field: %s", g.id, field, strings.TrimSpace(line))
				break
			}
		}
	}
}

// linesWhere are the gateway's log lines that match.
func (g *gateway) linesWhere(match func(string) bool) []string {
	var found []string
	for line := range strings.Lines(g.logs()) {
		if match(line) {
			found = append(found, strings.TrimRight(line, "\r\n"))
		}
	}
	return found
}

// waitForLines waits up to 5 s for a log line that matches, and returns those there
// are.
func (g *gateway) waitForLines(t *testing.T, match func(string) bool) []string {
	t.Helper()
	return g.waitForAtLeast(t, match, 1)
}

// waitForAtLeast waits up to 5 s for n log lines that match, and returns those
// there are.
func (g *gateway) waitForAtLeast(t *testing.T, match func(string) bool, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		found := g.linesWhere(match)
		if len(found) >= n || time.Now().After(deadline) {
			return found
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Log lines.

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// personFields are the fields a log line would carry the claim maps' two person
// claims under, sub and oid. v1.7.0 writes jwt.sub by default, and the shipped
// files remove both (design.md, decision 5).
var personFields = []string{"jwt.sub", "jwt.oid"}

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

// fieldPattern matches a log line that has the field name, written name=value,
// name="value" or "name":"value", whatever its value.
func fieldPattern(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[\s{,])"?` + regexp.QuoteMeta(name) + `"?\s*[=:]`)
}

// logField is a field's value in a log line written name=value, name="value" or
// "name":"value", and whether the line has the field.
func logField(line, name string) (string, bool) {
	re := regexp.MustCompile(`(?:^|[\s{,])"?` + regexp.QuoteMeta(name) + `"?\s*[=:]\s*("(?:[^"\\]|\\.)*"|[^\s,}]+)`)
	m := re.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	value := m[1]
	if unquoted, err := strconv.Unquote(value); err == nil {
		value = unquoted
	}
	return value, true
}

// answered matches the log line of a request that got status.
func answered(status int) func(string) bool {
	want := strconv.Itoa(status)
	return func(line string) bool {
		got, ok := logField(line, "http.status")
		return ok && got == want
	}
}

// wantField wants a log line's field to hold want.
func wantField(t *testing.T, line, name, want string) {
	t.Helper()
	got, ok := logField(line, name)
	switch {
	case !ok:
		t.Errorf("the log line has no %s field: %s", name, line)
	case got != want:
		t.Errorf("the log line's %s is %q, want %q: %s", name, got, want, line)
	}
}

// Configs.

// sayHello is design.md's say-hello request's body: one user message, "Say hello".
func sayHello(model string) map[string]any {
	return map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": "Say hello"}},
	}
}

// callerCheckConfig is design.md's caller-check gateway's config. From the shipped
// file: gateways.default's jwtAuth and authorization, and frontendPolicies.logging.
// Added for the test: one public model, model-x, at the stub upstream. Its provider
// sets no key, so a token the gateway kept would reach the stub (AURO-7's checks of
// 10 Nov).
func callerCheckConfig(t *testing.T, s *stub) []byte {
	t.Helper()
	shipped := parseYAML(t, shippedConfig)
	from, ok := dig(shipped, "gateways", "default").(map[string]any)
	if !ok {
		t.Fatalf("%s has no gateways.default", shippedConfig)
	}
	def := map[string]any{"port": 4000}
	for _, name := range []string{"jwtAuth", "authorization"} {
		value, ok := from[name]
		if !ok || value == nil {
			t.Fatalf("%s's gateways.default sets no %s", shippedConfig, name)
		}
		def[name] = value
	}
	logging := dig(shipped, "frontendPolicies", "logging")
	if logging == nil {
		t.Fatalf("%s sets no frontendPolicies.logging", shippedConfig)
	}
	return marshalYAML(t, map[string]any{
		"frontendPolicies": map[string]any{"logging": logging},
		"gateways":         map[string]any{"default": def},
		"llm": map[string]any{
			"providers": []any{map[string]any{
				"name":     "stub",
				"provider": "ollama",
				"params":   map[string]any{"baseUrl": s.url() + "/v1"},
			}},
			"models": []any{map[string]any{
				"name":     "model-x",
				"provider": map[string]any{"reference": "stub"},
				"params":   map[string]any{"model": stubModel},
			}},
		},
	})
}

// claimMap is the three claim names a deployment sets for the one issuer it trusts
// (design.md, decision 4).
type claimMap struct{ agent, person, delegation string }

// laptopClaims are Keycloak's names, which laptops and DAE set, and which the
// caller-check gateway and the end-to-end stack run with unless a scenario names
// Entra's.
var laptopClaims = claimMap{agent: "azp", person: "sub", delegation: "sid"}

// set puts the map's three names in env, over any already there, and returns env.
func (m claimMap) set(env map[string]string) map[string]string {
	env["AGENTGATEWAY_AGENT_CLAIM"] = m.agent
	env["AGENTGATEWAY_PERSON_CLAIM"] = m.person
	env["AGENTGATEWAY_DELEGATION_CLAIM"] = m.delegation
	return env
}

// jwtEnv is the three JWT variables at the key server, the laptop's claim map, and
// a session key.
func jwtEnv(k *keyServer) map[string]string {
	return laptopClaims.set(map[string]string{
		"AGENTGATEWAY_JWT_ISSUER":   k.issuer,
		"AGENTGATEWAY_JWT_AUDIENCE": gatewayAudience,
		"AGENTGATEWAY_JWKS_URL":     k.jwksURL,
		"SESSION_KEY":               sessionKey,
	})
}

// startCallerCheck starts the caller-check gateway against s and k, and clears what
// the stub has received.
func startCallerCheck(t *testing.T, s *stub, k *keyServer) *gateway {
	t.Helper()
	g := startGateway(t, gatewayRun{config: callerCheckConfig(t, s), env: jwtEnv(k)})
	s.reset()
	return g
}

// stackConfig is the end-to-end stack's gateway config: a copy of the shipped
// config.yaml with AURO-7's stubbed provider changes, all in llm.providers. Each
// provider gets a baseUrl at the stub, ending /v1 for OpenAI and Anthropic and with
// no path for Azure. The azure provider gets a static key in defaults.auth, because
// a baseUrl drops Azure's default credential. And a fourth provider, local, is
// added at the stub ending /v1, as the laptop file's is. Everything else, the
// caller check, extAuthz and the models, is the shipped file's.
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

// stackEnv is the end-to-end stack's gateway's environment: jwtEnv's, which is the
// three JWT variables at the key server, the laptop's claim map and a session key,
// and the variables the shipped file names, with the test's own keys.
func stackEnv(k *keyServer) map[string]string {
	env := jwtEnv(k)
	env["OPENAI_API_KEY"] = openAIKey
	env["ANTHROPIC_API_KEY"] = anthropicKey
	env["AZURE_OPENAI_RESOURCE"] = "northwind-housing-test"
	return env
}
