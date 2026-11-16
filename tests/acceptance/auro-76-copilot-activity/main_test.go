//go:build acceptance

// Package copilotactivity holds the locked acceptance tests of AURO-76, written
// from the plan before any code exists (ADR-007, ADR-008). They treat the
// registry as a black box, as design.md's test strategy fixes:
//
//   - They build cmd/registry and run it against a dbtest database of their own,
//     seeded with the Northwind seed, with the registry's login made as AURO-71's
//     design says, and speak HTTP to it with Connect's bearer token.
//   - A fake Authorizer serves auro.authorizer.v1's Decide over gRPC, records every
//     request, and answers from a script. Before it answers, it looks up what the
//     request names on its own connection with a 1-second statement timeout, as
//     the real Authorizer's database would: the interaction, under the key-share
//     lock that decisions.decision's foreign key takes, and the identity of the
//     person the actor acted for. If either isn't there, it answers
//     FAILED_PRECONDITION, so a registry that calls Decide inside its own open
//     transaction fails the suite, not the walkthrough.
//   - They arrange and read state with plain SQL through dbtest's Pool, against
//     the tables of AURO-67's contract.sql. A console session is made as sign-in
//     makes one (console-login): a row in auth.session keyed by the sha256 of the
//     cookie.
//
// They import only the standard library, pgx, gRPC, protobuf, dbtest and the Go
// that make generate writes from proto/auro/authorizer/v1/authorizer.proto.
//
// Each Test is one requirement of specs/connect-ingest/spec.md, and each subtest
// is one of its scenarios, by name. Scenarios marked "(unit test)" are Connect's
// own Python tests, and the walkthrough is a person's, so neither is here.
package copilotactivity

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// workDir holds the built binary for the whole run.
var workDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "auro-76-acceptance-")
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
	built     string
	buildErr  error
)

// registryBinary builds cmd/registry once per run, and fails the test if that
// failed.
func registryBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() { built, buildErr = buildRegistry() })
	if buildErr != nil {
		t.Fatalf("build cmd/registry: %v", buildErr)
	}
	return built
}

// repoRoot is the folder holding go.mod: go test runs a package's tests in that
// package's directory.
func repoRoot() (string, error) {
	return filepath.Abs(filepath.Join("..", "..", ".."))
}

// The shell these tests embed when there is no console build, as in CI. They
// never ask for it: the registry embeds a console, and this is what AURO-71's
// tests do so that it builds and serves without one.
const (
	testShell = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Auro</title><script type="module" src="/assets/acceptance.js"></script></head>
<body><!-- auro-76 acceptance shell --></body>
</html>
`
	testAsset = "// auro-76 acceptance asset\n"
)

// buildRegistry runs go build from the repository root. If internal/console/dist
// has no index.html, it writes index.html and assets/acceptance.js there first,
// and removes only those two once the binary has embedded them.
func buildRegistry() (string, error) {
	root, err := repoRoot()
	if err != nil {
		return "", err
	}
	dist := filepath.Join(root, "internal", "console", "dist")
	index := filepath.Join(dist, "index.html")

	_, statErr := os.Stat(index)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		remove, err := writeTestShell(index, filepath.Join(dist, "assets"))
		defer remove()
		if err != nil {
			return "", fmt.Errorf("write the test shell into %s: %w", dist, err)
		}
	case statErr != nil:
		return "", statErr
	}

	binary := filepath.Join(workDir, "registry")
	cmd := exec.Command("go", "build", "-o", binary, "./cmd/registry")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w\n%s", err, output)
	}
	return binary, nil
}

// writeTestShell writes the two files and returns what removes them, and the
// assets folder too if it made it and nothing else has written there.
func writeTestShell(index, assets string) (func(), error) {
	var written []string
	madeAssets := false
	remove := func() {
		for _, path := range written {
			_ = os.Remove(path)
		}
		if madeAssets {
			_ = os.Remove(assets) // fails, harmlessly, if the folder isn't empty
		}
	}
	if _, err := os.Stat(assets); errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(assets, 0o750); err != nil {
			return remove, err
		}
		madeAssets = true
	}
	for _, file := range []struct{ path, body string }{
		{filepath.Join(assets, "acceptance.js"), testAsset},
		{index, testShell},
	} {
		if err := os.WriteFile(file.path, []byte(file.body), 0o600); err != nil {
			return remove, err
		}
		written = append(written, file.path)
	}
	return remove, nil
}
