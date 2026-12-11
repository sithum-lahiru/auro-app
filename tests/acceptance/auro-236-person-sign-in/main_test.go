//go:build acceptance

// Package personsignin holds the locked acceptance tests of AURO-236, written
// from the plan before any code exists (ADR-007, ADR-008). design.md's test
// strategy runs them on Postgres, through the callback, with AURO-71's fake
// issuer, so they treat the registry as a black box the way AURO-71's and
// AURO-134's tests do: they build cmd/registry, run it with exactly the env they
// choose against a dbtest database seeded with Northwind under a fake OIDC
// issuer of their own, speak HTTP to it, read and arrange the database by SQL,
// and read its JSON log lines. They import only the standard library, pgx and
// dbtest, which are on develop, so they compile before this change exists.
//
// The one Test is the requirement this change adds to console-login, "Sign-in
// admits only a person", and each subtest is one of its scenarios, by name.
// "the registry's error" is marked "(unit test)", so it belongs to the
// implementer and isn't here.
package personsignin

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

// TestMain makes the folder the binary is built into, runs every test, and
// removes the folder.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "auro-236-acceptance-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "make a work directory:", err)
		os.Exit(1)
	}
	workDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

var (
	buildOnce sync.Once
	binary    string
	buildErr  error
)

// registryBinary builds cmd/registry once per run, and fails the test if that
// failed.
func registryBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() { binary, buildErr = buildRegistry() })
	if buildErr != nil {
		t.Fatalf("build cmd/registry: %v", buildErr)
	}
	return binary
}

// buildRegistry runs go build from the repository root. It leaves
// internal/console/dist as it finds it, as AURO-134's locked tests do: the
// console is embedded as all:dist, so the build needs no console, and these
// tests never ask for the shell. AURO-71's tests write a shell there for the
// length of their own build, so a build that overlaps theirs can lose a file it
// listed, and the one retry covers that.
func buildRegistry() (string, error) {
	// go test runs a package's tests in that package's directory.
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		return "", err
	}
	out := filepath.Join(workDir, "registry")
	var output []byte
	for range 2 {
		cmd := exec.Command("go", "build", "-o", out, "./cmd/registry")
		cmd.Dir = root
		if output, err = cmd.CombinedOutput(); err == nil {
			return out, nil
		}
	}
	return "", fmt.Errorf("%w\n%s", err, output)
}
