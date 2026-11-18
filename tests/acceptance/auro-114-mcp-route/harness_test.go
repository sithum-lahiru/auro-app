//go:build acceptance

package mcproute

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// Paths are relative to the repository root, as the scenarios write them.
const (
	shippedConfig     = "config/agentgateway/config.yaml"
	laptopConfig      = "config/agentgateway/config.local.yaml"
	laptopCompose     = "deploy/compose/compose.yaml"
	laptopEnvExample  = "deploy/.env.example"
	coolifyCompose    = "deploy/compose/coolify.yaml"
	coolifyEnvExample = "deploy/compose/coolify.env.example"
	bootstrapSQL      = "internal/db/bootstrap.sql"
	northwindSeed     = "demo/northwind/seed.sql"
	stubPackage       = "./tests/acceptance/auro-114-mcp-route/stub"
)

// configFiles are both gateway config files, the shipped one first.
var configFiles = []string{shippedConfig, laptopConfig}

// testLabel marks every container, network and image these tests make, so what a
// killed run leaves behind is found by
// docker ps -a --filter label=auro.acceptance=auro-114-mcp-route.
const testLabel = "auro.acceptance=auro-114-mcp-route"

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

// dockerCLI runs docker from the repository root, with stdin as its input when it
// isn't nil, and dockerEnv and env as its whole environment. It returns an error
// only when docker couldn't run at all.
func dockerCLI(ctx context.Context, stdin io.Reader, env []string, args ...string) (result, error) {
	dir, err := root()
	if err != nil {
		return result{}, err
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = dir
	cmd.Env = append(dockerEnv(), env...)
	cmd.Stdin = stdin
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
	r, err := dockerCLI(t.Context(), nil, nil, args...)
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
		t.Fatalf("docker %s failed:\n%s", strings.Join(args, " "), tail(r.output()))
	}
	return strings.TrimSpace(r.stdout)
}

// compose runs docker compose with env on top of dockerEnv.
func compose(t *testing.T, env []string, args ...string) result {
	t.Helper()
	r, err := dockerCLI(t.Context(), nil, env, append([]string{"compose"}, args...)...)
	if err != nil {
		t.Fatalf("docker compose did not run: %v", err)
	}
	return r
}

// detached runs docker on a context of its own. Cleanups need it, because a test's
// context is cancelled before they run, and so do reads that outlive the test that
// started the stack. A docker that couldn't run comes back as a failed result.
func detached(args ...string) result {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, err := dockerCLI(ctx, nil, nil, args...)
	if err != nil {
		return result{failed: true, stderr: err.Error()}
	}
	return r
}

// composeConfig is what docker compose config --format json prints. Services stay
// loose, so a scenario can tell a key that's absent from one that's set.
type composeConfig struct {
	Name     string                    `json:"name"`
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

// environment is a service's environment by name, leaving out any name compose
// printed with no value.
func environment(service map[string]any) map[string]string {
	out := map[string]string{}
	env, _ := service["environment"].(map[string]any)
	for name, value := range env {
		if value != nil {
			out[name] = text(value)
		}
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

// ensureImage pulls image if this machine lacks it, and returns it.
func ensureImage(t *testing.T, image string) string {
	t.Helper()
	if image == "" {
		t.Fatal("a service names no image")
	}
	if docker(t, "image", "inspect", image).failed {
		mustDocker(t, "pull", image)
	}
	return image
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

// stringList is v as a list of strings, or nil when it's anything else.
func stringList(v any) []string {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil
		}
		out = append(out, s)
	}
	return out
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
