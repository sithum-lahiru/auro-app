//go:build acceptance

// Package signout holds the locked acceptance tests of AURO-134, written from
// the plan before any code exists (ADR-007, ADR-008). design.md's test strategy
// says they run on Postgres, as AURO-71's do, so they treat the registry as a
// black box the same way: they build cmd/registry, run it with exactly the env
// they choose against a dbtest database and a fake OIDC issuer of their own,
// speak HTTP to it, read auth.session by SQL, and read its JSON log lines. They
// import only the standard library, pgx and dbtest, which are on develop, so
// they compile before this change exists.
//
// Each Test is one requirement of the change's specs/console-login/spec.md, and
// each subtest is one of its scenarios, by name. Only the scenarios this change
// adds or rewords are here, plus "an issuer with no end-session endpoint", which
// design.md's test strategy names. The scenarios it keeps word for word stay
// with AURO-71's and AURO-85's locked tests. Scenarios marked "(walkthrough)",
// "(walkthrough, by hand)" or "(unit test)" belong to Playwright, a person and
// the implementer.
//
// This suite supersedes AURO-71's "what is stored" subtest
// (tests/acceptance/auro-71-console-login/session_test.go), which looks for the
// ID token anywhere in the database. It fails once Keycloak's token is stored,
// as design.md expects. Nobody should fix it.
package signout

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
	dir, err := os.MkdirTemp("", "auro-134-acceptance-")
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
// internal/console/dist as it finds it, as AURO-119's locked tests do: the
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
