//go:build acceptance

// Package demoenvironment holds the locked acceptance tests of AURO-62, written
// from the plan before any of its files exist (ADR-007, ADR-008). design.md's test
// strategy fixes how they reach the change:
//
//   - the two Coolify files, through `docker compose config`, as AURO-67's
//     deploy_flow_test.go does
//   - the drift check, by running scripts/check-coolify-files.sh on the repository,
//     and on a mirror of its scripts/ and deploy/compose/ with one edit to
//     coolify.uat.yaml for each kind of drift
//   - deploy.yml and ci.yml, read as YAML
//   - deploy/tofu, through `git ls-files` and the files' text
//   - scripts/uat-reset.sh, with UAT_SSH replaced by a stub, against a throwaway
//     Postgres 16 container standing in for auro-uat-postgres
//
// They need Docker, git and make on the path, and whatever the drift check needs,
// such as jq, as make check-deploy does. None needs Azure, Entra, Coolify or a
// deployed environment: the scenarios that do are checked by hand, from
// demo/northwind/WALKTHROUGH.md and task 7.2.
//
// Each Test is one requirement of the change's specs, and each subtest one of its
// scenarios, by name. A subtest that isn't a scenario says which part of the
// requirement or of design.md it checks.
package demoenvironment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Paths are relative to the repository root, as the scenarios write them.
const (
	daeCompose = "deploy/compose/coolify.yaml"
	daeEnv     = "deploy/compose/coolify.env.example"
	uatCompose = "deploy/compose/coolify.uat.yaml"
	uatEnv     = "deploy/compose/coolify.uat.env.example"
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

func compose(t *testing.T, env []string, args ...string) cmdRun {
	t.Helper()
	return run(t, repoRoot(t), append(dockerEnv(), env...), "", 2*time.Minute, "docker", append([]string{"compose"}, args...)...)
}

type composeDependency struct {
	Condition string `json:"condition"`
}

type composeService struct {
	Image       string                       `json:"image"`
	Command     any                          `json:"command"`
	Entrypoint  any                          `json:"entrypoint"`
	PullPolicy  string                       `json:"pull_policy"`
	Restart     string                       `json:"restart"`
	DependsOn   map[string]composeDependency `json:"depends_on"`
	Environment map[string]any               `json:"environment"`
}

type composeConfig struct {
	Services map[string]composeService `json:"services"`
}

func loadComposeConfig(t *testing.T, envFile, file string) composeConfig {
	t.Helper()
	r := compose(t, nil, "--env-file", envFile, "-f", file, "config", "--format", "json")
	if r.failed() {
		t.Fatalf("docker compose config of %s failed:\n%s", file, r.stderr)
	}
	var config composeConfig
	if err := json.Unmarshal([]byte(r.stdout), &config); err != nil {
		t.Fatalf("parse docker compose config of %s: %v", file, err)
	}
	return config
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
