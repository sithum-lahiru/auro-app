//go:build acceptance

// Package mcproutes holds the locked acceptance tests of AURO-25, written from
// the plan before any code exists (ADR-007, ADR-008). design.md's test strategy
// fixes what they cover: only what compiles on the plan-only branch, which is
// the vendored ExtMCP copy's hash and the import rule through go list. They
// import only the standard library, so go mod tidy -diff stays empty, read
// files under the repository's root, and run go list from it. None needs a
// database, Docker, buf or a running server, only go on the path, as make check
// does.
//
// Each Test is one scenario of specs/tool-access/spec.md, named after it.
// Scenarios marked "(unit test)" are the implementer's, because what they call
// doesn't exist when these tests are vetted, and are not here.
package mcproutes

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// module is the Go module's path, as go.mod declares it.
const module = "github.com/Type-B-Digital/auro"

// root is the repository's root: go test runs a package's tests in its directory.
func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}

// readFile is a file under the repository's root, failing the test when it
// can't be read.
func readFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return data
}

// goPath is go on the path, failing the test when it isn't there.
func goPath(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("go is not on the path, and these tests need it as make check does: %v", err)
	}
	return path
}

// internalDeps maps each package under internal/ to every package it depends
// on, directly or not. A package's Deps is what go list -deps prints for it,
// less the package itself, so one run covers every package. Imports made only
// by test files don't count, as they don't for go list -deps.
func internalDeps(t *testing.T) map[string][]string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), goPath(t),
		"list", "-f", "{{.ImportPath}}{{range .Deps}} {{.}}{{end}}", "./internal/...")
	cmd.Dir = root(t)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./internal/... failed: %v\n%s", err, stderr.Bytes())
	}

	deps := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		deps[fields[0]] = fields[1:]
	}
	if len(deps) == 0 {
		t.Fatalf("go list ./internal/... listed no packages\n%s", stderr.Bytes())
	}
	return deps
}
