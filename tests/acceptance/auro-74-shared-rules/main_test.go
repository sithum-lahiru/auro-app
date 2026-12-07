//go:build acceptance

// Package sharedrules holds the locked acceptance tests of AURO-74, written
// from the plan before any code exists (ADR-007, ADR-008). They drive the built
// binary through AURO-19's `authorizer -cases`, as AURO-19's and AURO-107's
// locked tests do:
//
//  1. start a database with dbtest.New and Seed, and create a login holding
//     auro_authorizer through the superuser pool;
//  2. add policies, their registry.policy_rule rows and their
//     registry.policy_scope rows with SQL, where a scenario needs them;
//  3. write a PolicyCaseFile to a temp folder, build ./cmd/authorizer, and run
//     `authorizer -cases <file>` with DATABASE_URL;
//  4. compare each line of stdout with what the scenario says: result,
//     reason_code, the winning rule and its policy, routed_to and, where a
//     scenario names them, matched and reason.
//
// They import only the standard library, go.yaml.in/yaml/v3 and dbtest, never
// internal/policy, internal/policy/repo or authorizerpb, so they compile from
// the day they're locked. Tables and columns are AURO-67's contract.sql. Every
// name is Northwind's.
//
// Each Test is one requirement of specs/cedar-evaluator/spec.md, and each
// subtest is one of its scenarios, by name. Scenarios marked "(unit test)" are
// the implementer's, and are not here: every scenario of
// specs/policy-repo/spec.md, the group scope (a token's claims, which a case
// can't carry), the cached sets, and the unknown scope kind (which the
// registry's CHECK keeps out). "a shared rule with two texts is refused" isn't
// here either: registry.rule.key is unique, so two rows for one key always carry
// the same text through the registry, and only a hand-built Source reaches the
// refusal, which design.md's test strategy makes a unit test.
package sharedrules

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// workDir holds the built binary for the whole run.
var workDir string

// TestMain makes a work folder for the built binary and removes it after the
// run. It always calls m.Run.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "auro-74-acceptance-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "make a work directory:", err)
		os.Exit(1)
	}
	workDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// repoRoot is the repository's root: go test runs a package's tests in its
// directory.
func repoRoot() (string, error) {
	return filepath.Abs(filepath.Join("..", "..", ".."))
}

func root(t *testing.T) string {
	t.Helper()
	dir, err := repoRoot()
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}

var (
	buildOnce sync.Once
	binary    string
	buildErr  error
)

// authorizerBinary builds cmd/authorizer once per run, and fails the test if
// that failed.
func authorizerBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() { binary, buildErr = buildAuthorizer() })
	if buildErr != nil {
		t.Fatalf("build cmd/authorizer: %v", buildErr)
	}
	return binary
}

func buildAuthorizer() (string, error) {
	dir, err := repoRoot()
	if err != nil {
		return "", err
	}
	out := filepath.Join(workDir, "authorizer")
	cmd := exec.Command("go", "build", "-o", out, "./cmd/authorizer")
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w\n%s", err, output)
	}
	return out, nil
}
