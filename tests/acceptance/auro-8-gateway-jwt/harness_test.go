//go:build acceptance

package gatewayjwt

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
	shippedConfig        = "config/agentgateway/config.yaml"
	laptopConfig         = "config/agentgateway/config.local.yaml"
	localRealm           = "config/keycloak/auro-realm.json"
	daeRealm             = "config/keycloak/auro-realm.dae.json"
	laptopCompose        = "deploy/compose/compose.yaml"
	laptopEnvExample     = "deploy/.env.example"
	coolifyCompose       = "deploy/compose/coolify.yaml"
	coolifyEnvExample    = "deploy/compose/coolify.env.example"
	authorizerDockerfile = "cmd/authorizer/Dockerfile"
)

var (
	// configFiles are both gateway config files, the shipped one first.
	configFiles = []string{shippedConfig, laptopConfig}

	// realmFiles are both realm files, the laptop's first.
	realmFiles = []string{localRealm, daeRealm}
)

// daeValueNames are the gateway's seven values in coolify.env.example, as AURO-7's
// design names them.
var daeValueNames = []string{
	"OPENAI_API_KEY",
	"ANTHROPIC_API_KEY",
	"AZURE_OPENAI_RESOURCE",
	"AZURE_TENANT_ID",
	"AZURE_CLIENT_ID",
	"AZURE_CLIENT_SECRET",
	"AGENTGATEWAY_SESSION_KEY",
}

// testLabel marks every container these tests make, so one that a killed run leaves
// behind is found by docker ps -a --filter label=auro.acceptance=auro-8-gateway-jwt.
const testLabel = "auro.acceptance=auro-8-gateway-jwt"

// The repository.

// root is the repository's root: go test runs a package's tests in its directory.
func root() (string, error) {
	return filepath.Abs(filepath.Join("..", "..", ".."))
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := root()
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}

func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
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

func marshalYAML(t *testing.T, doc any) []byte {
	t.Helper()
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("write a config as YAML: %v", err)
	}
	return data
}

// gatewayNames are the keys under a config file's gateways, sorted. A file with
// none fails the test.
func gatewayNames(t *testing.T, file string, doc map[string]any) []string {
	t.Helper()
	gateways, ok := doc["gateways"].(map[string]any)
	if !ok || len(gateways) == 0 {
		t.Fatalf("%s has no gateways", file)
	}
	return slices.Sorted(maps.Keys(gateways))
}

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

// daeValues are the gateway's seven values from coolify.env.example, as the
// gateway's container sees them: compose passes AGENTGATEWAY_SESSION_KEY as
// SESSION_KEY.
func daeValues(t *testing.T) map[string]string {
	t.Helper()
	example := envExample(t, coolifyEnvExample)
	values := map[string]string{}
	for _, name := range daeValueNames {
		value, ok := example[name]
		if !ok {
			t.Fatalf("%s has no %s", coolifyEnvExample, name)
		}
		if name == "AGENTGATEWAY_SESSION_KEY" {
			name = "SESSION_KEY"
		}
		values[name] = value
	}
	return values
}

// daeIssuer is coolify.env.example's KEYCLOAK_PUBLIC_URL followed by /realms/auro.
func daeIssuer(t *testing.T) string {
	t.Helper()
	public := envExample(t, coolifyEnvExample)["KEYCLOAK_PUBLIC_URL"]
	if public == "" {
		t.Fatalf("%s has no KEYCLOAK_PUBLIC_URL", coolifyEnvExample)
	}
	return public + "/realms/auro"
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

// unset reports whether a compose key is missing or empty.
func unset(v any) bool {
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

// images holds each compose.yaml service's image once this run has made sure
// Docker has it.
var images sync.Map

// pinnedImage is the image deploy/compose/compose.yaml names for service, pulled
// first if this machine lacks it, so that no start a scenario times includes a
// download.
func pinnedImage(t *testing.T, service string) string {
	t.Helper()
	if image, ok := images.Load(service); ok {
		return image.(string)
	}
	image := text(loadCompose(t, laptopEnvExample, laptopCompose).service(t, service)["image"])
	if image == "" {
		t.Fatalf("%s's %s service names no image", laptopCompose, service)
	}
	if docker(t, "image", "inspect", image).failed {
		mustDocker(t, "pull", image)
	}
	images.Store(service, image)
	return image
}

// Containers.

// container is one container this run made. It's removed when the test that made
// it ends.
type container struct {
	id   string
	what string // what it is, for failure messages
}

// newContainer runs docker create with the run's label and args.
func newContainer(t *testing.T, what string, args ...string) *container {
	t.Helper()
	c := &container{what: what}
	c.id = lastLine(mustDocker(t, append([]string{"create", "--label", testLabel}, args...)...))
	t.Cleanup(func() { detached("rm", "--force", "--volumes", c.id) })
	return c
}

func (c *container) start(t *testing.T) {
	t.Helper()
	mustDocker(t, "start", c.id)
}

// copyIn copies a file, or a folder's contents when src ends /., from this machine
// into the container.
func (c *container) copyIn(t *testing.T, src, dst string) {
	t.Helper()
	mustDocker(t, "cp", src, c.id+":"+dst)
}

// state is the container's status, such as running or exited, and its exit code.
func (c *container) state(t *testing.T) (string, int) {
	t.Helper()
	out := mustDocker(t, "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", c.id)
	status, code, _ := strings.Cut(out, " ")
	n, err := strconv.Atoi(code)
	if err != nil {
		t.Fatalf("docker inspect printed %q, want a status and an exit code", out)
	}
	return status, n
}

// wantRunning fails the test, with the container's log, unless it's running.
func (c *container) wantRunning(t *testing.T, doing string) {
	t.Helper()
	if status, code := c.state(t); status != "running" {
		t.Fatalf("%s is %s, exit %d, while %s:\n%s", c.what, status, code, doing, tail(c.logs()))
	}
}

// exitCode waits up to within for the container to stop, and returns its exit
// code. One still running then has started to serve, which fails the test.
func (c *container) exitCode(t *testing.T, within time.Duration) int {
	t.Helper()
	started := time.Now()
	for {
		if status, code := c.state(t); status == "exited" || status == "dead" {
			return code
		}
		if time.Since(started) > within {
			t.Fatalf("%s was still running after %s:\n%s", c.what, within, tail(c.logs()))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// ip is the container's address on Docker's default bridge, where every container
// these tests make sits.
func (c *container) ip(t *testing.T) string {
	t.Helper()
	out := mustDocker(t, "inspect", "--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}", c.id)
	fields := strings.Fields(out)
	if len(fields) == 0 {
		t.Fatalf("%s has no address on a Docker network", c.what)
	}
	return fields[0]
}

// published is where this machine reaches the container's port, as host:port.
func (c *container) published(t *testing.T, port string) string {
	t.Helper()
	r := docker(t, "port", c.id, port)
	if r.failed || strings.TrimSpace(r.stdout) == "" {
		t.Fatalf("%s publishes no %s:\n%s\n%s", c.what, port, r.output(), tail(c.logs()))
	}
	return firstLine(r.stdout)
}

// logs is everything the container has written, stdout and stderr together, with
// any terminal colour codes taken out.
func (c *container) logs() string {
	return stripANSI(detached("logs", c.id).output())
}

// writeEnvFile writes env as a file for docker's --env-file, which takes each value
// as written.
func writeEnvFile(t *testing.T, env map[string]string) string {
	t.Helper()
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&b, "%s=%s\n", name, env[name])
	}
	path := filepath.Join(t.TempDir(), "container.env")
	writeFile(t, path, []byte(b.String()))
	return path
}

// HTTP.

// reply is one answer from a gateway.
type reply struct {
	status  int
	body    []byte
	elapsed time.Duration
}

// client waits as long as a call through the gateway could take.
var client = &http.Client{Timeout: 30 * time.Second}

// pollClient is for readiness polls, which try again.
var pollClient = &http.Client{Timeout: 2 * time.Second}

// send makes one request, with body as JSON when it isn't nil, and header added.
func send(c *http.Client, method, target string, body any, header http.Header) (reply, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return reply{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, target, reader)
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
	started := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return reply{}, err
	}
	return reply{status: resp.StatusCode, body: data, elapsed: time.Since(started)}, nil
}

// errorField is error.<name> in an OpenAI-style error body, or nil.
func errorField(body []byte, name string) any {
	return dig(decodeJSON(body), "error", name)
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

// walk calls fn for every key of every map in v, with the keys and list indexes
// that lead to it.
func walk(v any, path []string, fn func(path []string, value any)) {
	switch v := v.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			p := append(slices.Clone(path), key)
			fn(p, v[key])
			walk(v[key], p, fn)
		}
	case []any:
		for i, item := range v {
			walk(item, append(slices.Clone(path), strconv.Itoa(i)), fn)
		}
	}
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// stringList is a list's items as strings.
func stringList(v any) []string {
	var out []string
	for _, item := range list(v) {
		out = append(out, text(item))
	}
	return out
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}

// writeFile writes a file anyone can read, because the images run as users of
// their own and docker cp keeps the mode.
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
