//go:build acceptance

package llmroutes

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// Paths are relative to the repository root, as the scenarios write them.
const (
	shippedConfig     = "config/agentgateway/config.yaml"
	laptopConfig      = "config/agentgateway/config.local.yaml"
	gatewayDockerfile = "deploy/agentgateway/Dockerfile"
	laptopCompose     = "deploy/compose/compose.yaml"
	laptopEnvExample  = "deploy/.env.example"
	coolifyCompose    = "deploy/compose/coolify.yaml"
	coolifyEnvExample = "deploy/compose/coolify.env.example"
)

// configFiles are both config files, the shipped one first.
var configFiles = []string{shippedConfig, laptopConfig}

// The gateway's values in each env example, as design.md's Variables table names
// them: two on a laptop and seven on DAE.
var (
	laptopValueNames = []string{"OLLAMA_MODEL", "AGENTGATEWAY_SESSION_KEY"}
	daeValueNames    = []string{
		"OPENAI_API_KEY",
		"ANTHROPIC_API_KEY",
		"AZURE_OPENAI_RESOURCE",
		"AZURE_TENANT_ID",
		"AZURE_CLIENT_ID",
		"AZURE_CLIENT_SECRET",
		"AGENTGATEWAY_SESSION_KEY",
	}
)

// testLabel marks every container these tests make, so one that a killed run leaves
// behind is found by docker ps -a --filter label=auro.acceptance=auro-7-llm-routes.
const testLabel = "auro.acceptance=auro-7-llm-routes"

// The repository.

// root is the repository's root: go test runs a package's tests in its directory.
func root() (string, error) {
	return filepath.Abs(filepath.Join("..", "..", ".."))
}

func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	dir, err := root()
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return data
}

// parseYAML is one of the repository's YAML files, as maps and lists.
func parseYAML(t *testing.T, rel string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(readRepoFile(t, rel), &doc); err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	if doc == nil {
		t.Fatalf("%s holds no YAML mapping", rel)
	}
	return doc
}

// providers is a config file's llm.providers.
func providers(doc map[string]any) []any { return list(dig(doc, "llm", "providers")) }

// models is a config file's llm.models.
func models(doc map[string]any) []any { return list(dig(doc, "llm", "models")) }

// envExample reads an env example as docker compose reads an env file, near enough
// for an example: NAME=value lines and # comments, with one pair of quotes, or a
// trailing comment, taken off a value.
func envExample(t *testing.T, rel string) map[string]string {
	t.Helper()
	values := map[string]string{}
	for line := range strings.Lines(string(readRepoFile(t, rel))) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		} else if before, _, found := strings.Cut(value, " #"); found {
			value = strings.TrimSpace(before)
		}
		values[strings.TrimSpace(name)] = value
	}
	return values
}

// gatewayValues are the named values from an env example, as the gateway's container
// sees them: compose passes AGENTGATEWAY_SESSION_KEY as SESSION_KEY.
func gatewayValues(t *testing.T, rel string, names []string) map[string]string {
	t.Helper()
	example := envExample(t, rel)
	values := map[string]string{}
	for _, name := range names {
		value, ok := example[name]
		if !ok {
			t.Fatalf("%s has no %s", rel, name)
		}
		if name == "AGENTGATEWAY_SESSION_KEY" {
			name = "SESSION_KEY"
		}
		values[name] = value
	}
	return values
}

// laptopValues are the gateway's two values from deploy/.env.example.
func laptopValues(t *testing.T) map[string]string {
	t.Helper()
	return gatewayValues(t, laptopEnvExample, laptopValueNames)
}

// daeValues are the gateway's seven values from deploy/compose/coolify.env.example.
func daeValues(t *testing.T) map[string]string {
	t.Helper()
	return gatewayValues(t, coolifyEnvExample, daeValueNames)
}

// Docker.

// result is how a command ended. failed means a non-zero exit.
type result struct {
	failed bool
	stdout string
	stderr string
}

func (r result) output() string { return r.stdout + r.stderr }

// dockerEnv is what the docker CLI needs and no more, so a value in the developer's
// shell can't stand in for one an env example should document.
func dockerEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name == "PATH" || name == "HOME" || strings.HasPrefix(name, "DOCKER_") || strings.HasPrefix(name, "XDG_") {
			env = append(env, entry)
		}
	}
	return env
}

// dockerCLI runs docker from the repository root, with dockerEnv and env as its
// whole environment. It returns an error only when docker couldn't run at all.
func dockerCLI(ctx context.Context, env []string, args ...string) (result, error) {
	dir, err := root()
	if err != nil {
		return result{}, err
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = dir
	cmd.Env = append(dockerEnv(), env...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return result{}, err
	}
	return result{failed: err != nil, stdout: stdout.String(), stderr: stderr.String()}, nil
}

func docker(t *testing.T, args ...string) result {
	t.Helper()
	r, err := dockerCLI(t.Context(), nil, args...)
	if err != nil {
		t.Fatalf("docker %s did not run: %v", strings.Join(args, " "), err)
	}
	return r
}

// mustDocker fails the test unless docker exits 0, and returns its stdout, trimmed.
func mustDocker(t *testing.T, args ...string) string {
	t.Helper()
	r := docker(t, args...)
	if r.failed {
		t.Fatalf("docker %s failed:\n%s", strings.Join(args, " "), r.output())
	}
	return strings.TrimSpace(r.stdout)
}

// compose runs docker compose with env on top of dockerEnv. Values set this way win
// over an --env-file's, as a shell's do.
func compose(t *testing.T, env []string, args ...string) result {
	t.Helper()
	r, err := dockerCLI(t.Context(), env, append([]string{"compose"}, args...)...)
	if err != nil {
		t.Fatalf("docker compose did not run: %v", err)
	}
	return r
}

// detached runs docker on a context of its own. Cleanups need it, because the test's
// context is cancelled before they run, and so do reads that mustn't fail the test.
// A docker that couldn't run comes back as a failed result.
func detached(args ...string) result {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, err := dockerCLI(ctx, nil, args...)
	if err != nil {
		return result{failed: true, stderr: err.Error()}
	}
	return r
}

// composeConfig is what docker compose config --format json prints. Services stay
// loose, so a scenario can tell a key that's absent from one that's set.
type composeConfig struct {
	Services map[string]map[string]any `json:"services"`
}

func loadCompose(t *testing.T, envFile, file string) composeConfig {
	t.Helper()
	r := compose(t, nil, "--env-file", envFile, "-f", file, "config", "--format", "json")
	if r.failed {
		t.Fatalf("docker compose --env-file %s -f %s config failed:\n%s", envFile, file, r.stderr)
	}
	var config composeConfig
	if err := json.Unmarshal([]byte(r.stdout), &config); err != nil {
		t.Fatalf("parse what docker compose config printed for %s: %v", file, err)
	}
	return config
}

func (c composeConfig) service(t *testing.T, name string) map[string]any {
	t.Helper()
	service, ok := c.Services[name]
	if !ok {
		t.Fatalf("no %s service; there are %q", name, slices.Sorted(maps.Keys(c.Services)))
	}
	return service
}

// environment is a service's environment by name. A name with no value maps to "".
func environment(service map[string]any) map[string]string {
	out := map[string]string{}
	env, _ := service["environment"].(map[string]any)
	for name, value := range env {
		out[name] = text(value)
	}
	return out
}

// absent reports whether a compose key is missing or empty.
func absent(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}

// Images.

// composeImage is the agentgateway image compose.yaml names, as compose reads it.
func composeImage(t *testing.T) string {
	t.Helper()
	image := text(loadCompose(t, laptopEnvExample, laptopCompose).service(t, "agentgateway")["image"])
	if image == "" {
		t.Fatalf("%s's agentgateway service names no image", laptopCompose)
	}
	return image
}

// present holds the images this run has already made sure of.
var present sync.Map

// pinnedImage is composeImage, pulled first if this machine lacks it, so that no
// start a scenario times includes a download.
func pinnedImage(t *testing.T) string {
	t.Helper()
	image := composeImage(t)
	if _, ok := present.Load(image); !ok {
		if docker(t, "image", "inspect", image).failed {
			mustDocker(t, "pull", image)
		}
		present.Store(image, true)
	}
	return image
}

// buildGatewayImage builds deploy/agentgateway/Dockerfile from the repository root,
// as make image-agentgateway does, and removes the image when the test ends.
func buildGatewayImage(t *testing.T) string {
	t.Helper()
	tag := "auro-agentgateway:acceptance-" + randomHex(6)
	r := docker(t, "build", "--file", gatewayDockerfile, "--tag", tag, ".")
	if r.failed {
		t.Fatalf("docker build --file %s failed:\n%s", gatewayDockerfile, tail(r.output()))
	}
	t.Cleanup(func() { detached("image", "rm", "--force", tag) })
	return tag
}

// Gateways.

// gateway is one agentgateway container, published on a free port of 127.0.0.1.
type gateway struct {
	id   string
	base string // http://127.0.0.1:<port>, once it's known
}

// launch is how a gateway runs.
type launch struct {
	image string

	// config, when set, is copied to /config.yaml, and the gateway runs with
	// -f /config.yaml. When it's nil, the image runs its own command.
	config []byte

	// env is the container's environment beyond the image's own, and all of it.
	env map[string]string
}

// exampleLaunch is the pinned image with a config file and its env example's
// values: config.yaml with coolify.env.example's, and config.local.yaml with
// deploy/.env.example's.
func exampleLaunch(t *testing.T, file string) launch {
	t.Helper()
	l := launch{image: pinnedImage(t), config: readRepoFile(t, file)}
	switch file {
	case shippedConfig:
		l.env = daeValues(t)
	case laptopConfig:
		l.env = laptopValues(t)
	default:
		t.Fatalf("no env example goes with %s", file)
	}
	return l
}

// create makes the container without starting it, and removes it when the test
// ends. host.docker.internal is mapped to Docker's host-gateway, where the stub is.
func create(t *testing.T, l launch) *gateway {
	t.Helper()
	dir := t.TempDir()
	var env strings.Builder
	for _, name := range slices.Sorted(maps.Keys(l.env)) {
		fmt.Fprintf(&env, "%s=%s\n", name, l.env[name])
	}
	envPath := filepath.Join(dir, "gateway.env")
	writeFile(t, envPath, []byte(env.String()))

	args := []string{
		"create", "--label", testLabel,
		"--publish", "127.0.0.1::4000",
		"--add-host", "host.docker.internal:host-gateway",
		"--env-file", envPath,
		l.image,
	}
	if l.config != nil {
		args = append(args, "-f", "/config.yaml")
	}
	g := &gateway{id: lastLine(mustDocker(t, args...))}
	t.Cleanup(func() { detached("rm", "--force", g.id) })

	if l.config != nil {
		path := filepath.Join(dir, "config.yaml")
		writeFile(t, path, l.config)
		mustDocker(t, "cp", path, g.id+":/config.yaml")
	}
	return g
}

// start starts the gateway and waits until it answers GET /v1/models with 200, for
// at most the 30 seconds the scenarios allow.
func (g *gateway) start(t *testing.T) {
	t.Helper()
	started := time.Now()
	mustDocker(t, "start", g.id)
	for {
		if g.base == "" {
			if r := docker(t, "port", g.id, "4000/tcp"); !r.failed && strings.TrimSpace(r.stdout) != "" {
				g.base = "http://" + firstLine(r.stdout)
			}
		}
		if g.base != "" {
			resp, err := send(pollClient, http.MethodGet, g.base+"/v1/models", nil, nil)
			if err == nil && resp.status == http.StatusOK {
				return
			}
		}
		if status, _ := g.state(t); status != "running" {
			t.Fatalf("the gateway is %s, and never answered GET /v1/models:\n%s", status, tail(g.logs()))
		}
		if time.Since(started) > 30*time.Second {
			t.Fatalf("the gateway didn't answer GET /v1/models with 200 within 30 s:\n%s", tail(g.logs()))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// startToExit starts the gateway and waits up to 30 s for it to stop, and returns its
// exit code. One still running then has started to serve, which fails the test.
func (g *gateway) startToExit(t *testing.T) int {
	t.Helper()
	started := time.Now()
	mustDocker(t, "start", g.id)
	for {
		if status, code := g.state(t); status == "exited" || status == "dead" {
			return code
		}
		if time.Since(started) > 30*time.Second {
			t.Fatalf("the gateway was still running after 30 s, so it didn't refuse to start:\n%s", tail(g.logs()))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// state is the container's status, such as running or exited, and its exit code.
func (g *gateway) state(t *testing.T) (string, int) {
	t.Helper()
	out := mustDocker(t, "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", g.id)
	status, code, _ := strings.Cut(out, " ")
	n, err := strconv.Atoi(code)
	if err != nil {
		t.Fatalf("docker inspect printed %q, want a status and an exit code", out)
	}
	return status, n
}

// logs is everything the gateway has written, stdout and stderr together.
func (g *gateway) logs() string {
	return detached("logs", g.id).output()
}

// sensitive is every value no gateway's log may hold, by what it is.
func sensitive() map[string]string {
	return map[string]string{
		"the prompt's canary":      promptCanary,
		"the reply's canary":       replyCanary,
		"the test's OpenAI key":    openAIKey,
		"the test's Anthropic key": anthropicKey,
		"the test's Azure key":     azureKey,
		"the test's session key":   sessionKey,
		"the caller's token":       callerToken,
	}
}

// wantNothingSensitive fails the test if the gateway's log holds a canary or a key.
func (g *gateway) wantNothingSensitive(t *testing.T) {
	t.Helper()
	logs := g.logs()
	values := sensitive()
	for _, what := range slices.Sorted(maps.Keys(values)) {
		if strings.Contains(logs, values[what]) {
			t.Errorf("nothing sensitive in the log: gateway %.12s logged %s", g.id, what)
		}
	}
}

// HTTP.

// reply is one answer from a gateway.
type reply struct {
	status int
	body   []byte
}

// client waits as long as a call through the gateway could take.
var client = &http.Client{Timeout: 30 * time.Second}

// pollClient is for readiness polls, which try again.
var pollClient = &http.Client{Timeout: 2 * time.Second}

// send makes one request, with body as JSON when it isn't nil, and header added.
func send(c *http.Client, method, url string, body any, header http.Header) (reply, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return reply{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return reply{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	resp, err := c.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return reply{}, err
	}
	return reply{status: resp.StatusCode, body: data}, nil
}

// chat posts body to /v1/chat/completions, with header added.
func (g *gateway) chat(t *testing.T, body map[string]any, header http.Header) reply {
	t.Helper()
	resp, err := send(client, http.MethodPost, g.base+"/v1/chat/completions", body, header)
	if err != nil {
		t.Fatalf("POST /v1/chat/completions: %v\ngateway log:\n%s", err, tail(g.logs()))
	}
	return resp
}

// models sends GET /v1/models.
func (g *gateway) models(t *testing.T) reply {
	t.Helper()
	resp, err := send(client, http.MethodGet, g.base+"/v1/models", nil, nil)
	if err != nil {
		t.Fatalf("GET /v1/models: %v\ngateway log:\n%s", err, tail(g.logs()))
	}
	return resp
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

// JSON, YAML and text.

// decodeJSON is data as maps and lists, or nil when it isn't JSON.
func decodeJSON(data []byte) any {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return nil
	}
	return v
}

// dig follows path through maps and lists, a string for a map's key and an int for a
// list's index, and returns nil when a step is missing.
func dig(v any, path ...any) any {
	for _, step := range path {
		switch step := step.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[step]
		case int:
			l, ok := v.([]any)
			if !ok || step < 0 || step >= len(l) {
				return nil
			}
			v = l[step]
		default:
			return nil
		}
	}
	return v
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}

// writeFile writes a file anyone can read, because the gateway's image runs as a
// user of its own and docker cp keeps the mode.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndex(s, "\n")+1:])
}

// tail is the end of s, for failure messages.
func tail(s string) string {
	const keep = 4000
	if len(s) > keep {
		return "..." + s[len(s)-keep:]
	}
	return s
}
