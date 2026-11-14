//go:build acceptance

// Package authorizerserver holds the locked acceptance tests of AURO-18, written
// from the plan before any code exists (ADR-007, ADR-008). design.md's test
// strategy fixes how they reach the system, as a black box: they build
// cmd/authorizer, run it against a dbtest database with a login in role
// auro_authorizer, and speak gRPC to it with authorizerpb and grpc's health
// client. They read the decision log and the registry with plain SQL through
// dbtest's Pool, and the binary's stdout as JSON lines. They import only what is
// direct on develop: authorizerpb, grpc, protobuf's structpb, dbtest and pgx.
//
// Each Test is one requirement of specs/authorizer-server/spec.md, and each
// subtest is one of its scenarios, by name. Scenarios marked "(unit test)" are
// the implementer's and are not here, so a requirement that holds only those has
// no Test. The deploy-flow delta isn't locked either: design.md checks it with
// docker compose config.
package authorizerserver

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
	dir, err := os.MkdirTemp("", "auro-18-acceptance-")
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

// authorizerBinary builds cmd/authorizer once per run, and fails the test if that
// failed.
func authorizerBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() { binary, buildErr = buildAuthorizer() })
	if buildErr != nil {
		t.Fatalf("build cmd/authorizer: %v", buildErr)
	}
	return binary
}

// buildAuthorizer runs go build from the repository root. go test runs a
// package's tests in that package's directory.
func buildAuthorizer() (string, error) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		return "", err
	}
	out := filepath.Join(workDir, "authorizer")
	cmd := exec.Command("go", "build", "-o", out, "./cmd/authorizer")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%w\n%s", err, output)
	}
	return out, nil
}
