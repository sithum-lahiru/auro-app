//go:build acceptance

// Package uatgateway holds the locked acceptance tests of AURO-122, written from
// the plan before any of its files exist (ADR-007, ADR-008). design.md's test
// strategy fixes what they cover, its "Locked" table, and how they reach the
// change:
//
//   - the compose files, through `docker compose config`, as AURO-62's and AURO-8's
//     locked tests do
//   - the drift check, by running scripts/check-coolify-files.sh on the repository,
//     and on a mirror of its scripts/ and deploy/compose/ with one edit for each
//     kind of difference
//   - the pinned gateway image, for "a missing name", started with the shipped
//     config.yaml and a key server in this process
//   - scripts/uat-reset.sh, with UAT_SSH replaced by a stub, against a throwaway
//     Postgres 16 container standing in for auro-uat-postgres. Unlike AURO-62's,
//     the stub answers migrate's docker ps, docker start and docker wait with one
//     container, so the reset reaches the seed, and it records the standard input
//     of every psql the reset runs
//
// They need Docker with Compose v2, bash, git, make and jq on the path, and the
// network only to pull the pinned images. None needs Entra, Azure, Coolify or UAT.
// The "(walkthrough)" scenarios do, and people run them, with the results on
// AURO-122 in Plane (design.md, "Walkthroughs").
//
// Each Test is one requirement of the change's specs, and each subtest one of its
// scenarios, by name. A subtest that isn't a scenario says which part of the
// requirement it checks.
package uatgateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Paths are relative to the repository root, as the scenarios write them.
const (
	daeCompose    = "deploy/compose/coolify.yaml"
	daeEnv        = "deploy/compose/coolify.env.example"
	uatCompose    = "deploy/compose/coolify.uat.yaml"
	uatEnv        = "deploy/compose/coolify.uat.env.example"
	laptopCompose = "deploy/compose/compose.yaml"
	laptopEnv     = "deploy/.env.example"
	shippedConfig = "config/agentgateway/config.yaml"
)

// repoRoot works because go test runs a package's tests in that package's directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return root
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

// dockerEnv is what the docker CLI needs and no more, so a value in the developer's
// shell can't stand in for one an env example should document, or make the two
// Coolify files agree.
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

type cmdRun struct {
	code   int
	stdout string
	stderr string
}

func (r cmdRun) failed() bool   { return r.code != 0 }
func (r cmdRun) output() string { return r.stdout + r.stderr }

// run runs a command to its end in dir with exactly env, and stdin when it isn't
// empty. It fails the test only when the command can't start or outlives limit.
func run(t *testing.T, dir string, env []string, stdin string, limit time.Duration, name string, args ...string) cmdRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("%s %s was still running after %s:\n%s%s", name, strings.Join(args, " "), limit, stdout.String(), stderr.String())
	}
	if cmd.ProcessState == nil {
		t.Fatalf("run %s: %v", name, err)
	}
	return cmdRun{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

// compose runs docker compose from the root with env on top of dockerEnv. A value
// set this way wins over an --env-file's, as a shell's does.
func compose(t *testing.T, env []string, args ...string) cmdRun {
	t.Helper()
	return run(t, repoRoot(t), append(dockerEnv(), env...), "", 2*time.Minute, "docker", append([]string{"compose"}, args...)...)
}

// composeConfig is what docker compose config --format json prints. Services stay
// loose, so a scenario can tell a key that's absent from one that's set.
type composeConfig struct {
	Services map[string]map[string]any `json:"services"`
}

func loadCompose(t *testing.T, envFile, file string) composeConfig {
	t.Helper()
	r := compose(t, nil, "--env-file", envFile, "-f", file, "config", "--format", "json")
	if r.failed() {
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

// envExample reads an env example as docker compose reads an env file, near enough
// for an example: NAME=value lines and # comments, with one pair of quotes, or a
// trailing comment, taken off a value.
func envExample(t *testing.T, rel string) map[string]string {
	t.Helper()
	values := map[string]string{}
	for line := range strings.Lines(readRepoFile(t, rel)) {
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

// exampleValue is one value of an env example, which the test fails without.
func exampleValue(t *testing.T, rel, name string) string {
	t.Helper()
	value, ok := envExample(t, rel)[name]
	if !ok || value == "" {
		t.Fatalf("%s documents no value for %s", rel, name)
	}
	return value
}

// dig follows path through maps, and returns nil when a step is missing.
func dig(v any, path ...string) any {
	for _, step := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[step]
	}
	return v
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// stringList is a list's items as strings, whichever type Compose printed them as.
func stringList(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, fmt.Sprint(item))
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

// commandLine reads a command in either of the shapes Compose may print it.
func commandLine(command any) string {
	parts, ok := command.([]any)
	if !ok {
		return fmt.Sprint(command)
	}
	words := make([]string, 0, len(parts))
	for _, part := range parts {
		words = append(words, fmt.Sprint(part))
	}
	return strings.Join(words, " ")
}

// imageName is an image reference's last path segment, without its tag or digest.
func imageName(image string) string {
	image, _, _ = strings.Cut(image, "@")
	slash := strings.LastIndex(image, "/")
	if colon := strings.LastIndex(image, ":"); colon > slash {
		image = image[:colon]
	}
	return image[slash+1:]
}

// dependsOn reports whether a service depends on another, in either shape.
func dependsOn(service map[string]any, name string) bool {
	switch deps := service["depends_on"].(type) {
	case map[string]any:
		_, ok := deps[name]
		return ok
	case []any:
		for _, dep := range deps {
			if text(dep) == name {
				return true
			}
		}
	}
	return false
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

func containsAnyFold(s string, subs ...string) bool {
	for _, sub := range subs {
		if containsFold(s, sub) {
			return true
		}
	}
	return false
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}
