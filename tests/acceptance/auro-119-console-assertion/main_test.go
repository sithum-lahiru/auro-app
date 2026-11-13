//go:build acceptance

// Package consoleassertion holds the locked acceptance tests of AURO-119 for the
// issuer file, written from the plan before any code exists (ADR-007, ADR-008).
// They treat the registry as a black box, as AURO-71's do: they build
// cmd/registry, run it with exactly the env they choose against a dbtest
// database and a fake issuer on this machine, and read its exit code, its output
// and its HTTP answers. They import only the standard library and dbtest, which
// are on develop, so they compile before this change exists.
//
// The one Test is the modified requirement "Configuration fails closed" of
// specs/console-login/spec.md. Its subtests are the scenarios this change adds or
// rewords, by name: "an unset name in the file", for client_id; "an unsupported
// credential"; and "an assertion with no identity". The url half of the first,
// and the scenarios this change keeps word for word, are AURO-71's locked tests,
// which still run. The two "(unit test)" scenarios are the implementer's.
//
// The change's other two requirements are in exchange/ and vmidentity/, packages
// of their own. They call the Go packages this change adds to, as design.md's
// test strategy says, rather than the binary, and vmidentity's TestMain points
// its whole process's proxy variables at a recording proxy.
package consoleassertion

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

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "auro-119-acceptance-")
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
// internal/console/dist as it finds it, as AURO-67's locked tests do: AURO-68
// embeds the console as all:dist, so the build needs no console, and these tests
// never ask for the shell. AURO-71's tests write a shell there for the length of
// their own build, so a build that overlaps theirs can lose a file it listed, and
// the one retry covers that.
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
