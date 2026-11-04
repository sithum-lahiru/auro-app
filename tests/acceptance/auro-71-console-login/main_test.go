//go:build acceptance

// Package consolelogin holds the locked acceptance tests of AURO-71, written from
// the plan before any code exists (ADR-007, ADR-008). They treat the registry as a
// black box, as design.md's test strategy fixes: they build cmd/registry, run it
// against a dbtest database and a fake OIDC issuer of their own, and speak HTTP to
// it. They import only the standard library, pgx and dbtest.
//
// Each Test is one requirement of specs/console-login/spec.md, and each subtest is
// one of its scenarios, by name. Scenarios marked "(unit test)" or "(walkthrough)"
// are not here: they belong to the implementer and to Playwright.
package consolelogin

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
	dir, err := os.MkdirTemp("", "auro-71-acceptance-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "make a work directory:", err)
		os.Exit(1)
	}
	workDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// build is cmd/registry as these tests run it, and what its embedded console holds.
type build struct {
	binary    string
	shell     []byte // index.html, as the binary embeds it
	assetPath string // the URL path of one file under assets/
	asset     []byte
}

var (
	buildOnce sync.Once
	built     build
	buildErr  error
)

// registryBuild builds the binary once per run, and fails the test if that failed.
func registryBuild(t *testing.T) build {
	t.Helper()
	buildOnce.Do(func() { built, buildErr = buildRegistry() })
	if buildErr != nil {
		t.Fatalf("build cmd/registry: %v", buildErr)
	}
	return built
}

// The shell these tests embed when there is no console build, as in CI.
const (
	testShell = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Auro</title><script type="module" src="/assets/acceptance.js"></script></head>
<body><!-- auro-71 acceptance shell --></body>
</html>
`
	testAsset = "// auro-71 acceptance asset\n"
)

// buildRegistry runs go build from the repository root. If internal/console/dist
// has no index.html, it writes index.html and assets/acceptance.js there first, and
// removes only those two once the binary has embedded them. If a console build is
// there, it uses that build and the first file under assets/.
func buildRegistry() (build, error) {
	var out build
	// go test runs a package's tests in that package's directory.
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		return out, err
	}
	dist := filepath.Join(root, "internal", "console", "dist")
	index := filepath.Join(dist, "index.html")
	assets := filepath.Join(dist, "assets")

	_, statErr := os.Stat(index)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		remove, err := writeTestShell(index, assets)
		defer remove()
		if err != nil {
			return out, fmt.Errorf("write the test shell into %s: %w", dist, err)
		}
		out.shell = []byte(testShell)
		out.assetPath = "/assets/acceptance.js"
		out.asset = []byte(testAsset)
	case statErr != nil:
		return out, statErr
	default:
		if out.shell, err = os.ReadFile(index); err != nil {
			return out, err
		}
		entries, err := os.ReadDir(assets)
		if err != nil {
			return out, fmt.Errorf("%s holds a console build, but: %w", dist, err)
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			out.assetPath = "/assets/" + entry.Name()
			if out.asset, err = os.ReadFile(filepath.Join(assets, entry.Name())); err != nil {
				return out, err
			}
			break
		}
		if out.assetPath == "" {
			return out, fmt.Errorf("%s holds index.html but no file under assets/", dist)
		}
	}

	out.binary = filepath.Join(workDir, "registry")
	cmd := exec.Command("go", "build", "-o", out.binary, "./cmd/registry")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		return out, fmt.Errorf("%w\n%s", err, output)
	}
	return out, nil
}

// writeTestShell writes the two files and returns what removes them, and the assets
// folder too if it made it and nothing else has written there.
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
