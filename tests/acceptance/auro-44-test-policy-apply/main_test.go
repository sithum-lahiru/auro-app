//go:build acceptance

// Package testpolicyapply holds the locked acceptance tests of AURO-44, written
// from the plan before any code exists (ADR-007, ADR-008). They treat the auro
// CLI as a black box, at the surface design.md's "Interfaces" fixes:
//
//  1. start a database with dbtest.New, and Seed where a scenario wants the
//     seed, and create two logins through the superuser pool: one holding
//     auro_authorizer, which test-policy and `authorizer -cases` read with, and
//     one holding auro_registry, which apply writes with;
//  2. copy demo/northwind/policy/ to a temp folder, change it as the scenario
//     says, and for apply commit it in a Git repository made there;
//  3. build ./cmd/auro, and run `auro test-policy` or `auro apply` with
//     DATABASE_URL, reading the exit code, stdout and stderr;
//  4. read what apply wrote with plain SQL through dbtest's Pool, listen on
//     auro_apply with a connection of the test's own, and, where a scenario says
//     what the next ruleset holds, run `authorizer -cases` as AURO-19's tests do.
//
// They import only the standard library, go.yaml.in/yaml/v3, pgx and dbtest,
// never cmd/auro, internal/policy or internal/registry, so they compile from the
// day they're locked. Tables and columns are AURO-67's contract.sql, and
// registry.apply.summary is design.md's. Every name is Northwind's.
//
// The plan fixes the exit codes and the rows, and not the words the CLI prints.
// So a test reads the output only for the names a scenario says it holds: a
// case's name, a rule's key, a file, a version. Where a scenario says how a name
// is reported, the test says beside the check what it takes that to mean.
//
// The plan doesn't hold AURO-74's file formats, so no test writes a policy file
// or defaults.yaml from nothing. Each one is Northwind's own file, read as YAML
// and changed in place (repo_test.go), and each new rule is one of Northwind's
// rule files with one more Cedar clause.
//
// Each Test is one requirement of specs/policy-cli/spec.md, and each subtest is
// one of its scenarios, by name. "The gate (unit test)" is the implementer's,
// and is not here.
package testpolicyapply

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// workDir holds the built binaries for the whole run.
var workDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "auro-44-acceptance-")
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

// built is one of the repository's binaries, built once per run.
type built struct {
	once sync.Once
	path string
	err  error
}

var auroBuild, authorizerBuild built

func (b *built) binary(t *testing.T, name string) string {
	t.Helper()
	b.once.Do(func() { b.path, b.err = build(name) })
	if b.err != nil {
		t.Fatalf("build cmd/%s: %v", name, b.err)
	}
	return b.path
}

func build(name string) (string, error) {
	dir, err := repoRoot()
	if err != nil {
		return "", err
	}
	out := filepath.Join(workDir, name)
	cmd := exec.Command("go", "build", "-o", out, "./cmd/"+name)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w\n%s", err, output)
	}
	return out, nil
}

// auroBinary is cmd/auro, the CLI these tests run.
func auroBinary(t *testing.T) string {
	t.Helper()
	return auroBuild.binary(t, "auro")
}

// authorizerBinary is cmd/authorizer, whose -cases answers from the registry.
func authorizerBinary(t *testing.T) string {
	t.Helper()
	return authorizerBuild.binary(t, "authorizer")
}
