//go:build acceptance

// Package authorizerbinary holds the locked acceptance tests of AURO-30 that run
// the Authorizer's binary, written from the plan before any code exists (ADR-007,
// ADR-008). They drive it from outside, as AURO-18's locked tests do: they build
// cmd/authorizer, run it against a dbtest database with a login in role
// auro_authorizer, and speak gRPC to it. They read the decision log and the
// registry with plain SQL through dbtest's Pool, and the binary's stdout as JSON
// lines.
//
// Two specs' requirements are here:
//
//   - The two of specs/authorizer-server/spec.md that this change modifies and
//     whose scenarios run "the running Authorizer": "Every decision is recorded,
//     and nothing else is" and "The Authorizer's logs carry no content". Their
//     scenarios are AURO-18's, unchanged, so the running Authorizer is AURO-18's
//     design.md's: the seed, plus its four identities. The logs requirement's
//     other scenario runs a Service, in the parent directory.
//   - "Auro's headers never reach a model" of specs/gateway-decisions/spec.md.
//     Its scenarios name AURO-8's end-to-end stack: agentgateway, a key server
//     and a stub upstream, in Docker. These tests ask the binary's
//     envoy.service.auth.v3.Authorization/Check instead, with the CheckRequest the
//     gateway sends for the say-hello call, because what this change alters is
//     the Authorizer's answer behind the gateway. A call reaches the stub upstream
//     only when Check answers OK (AURO-8's "Only an allow lets a call through"),
//     and it reaches it without a header only when the allow names that header in
//     headers_to_remove, which agentgateway v1.7.0 honours (AURO-18's run of
//     11 Nov).
//
// The approval token's scenario also shows that cmd/authorizer fills Approvals:
// with nothing behind it, that call answers unavailable, as AURO-8 locked it.
//
// Each Test is one requirement, and each subtest is one of its scenarios, by
// name. The scenarios marked "(unit test)" are the implementer's.
package authorizerbinary

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// workDir holds the built binary for the whole run. TestMain makes it and
// removes it, so a run leaves no binary behind.
var workDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "auro-30-acceptance-")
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

// buildAuthorizer runs go build from the repository root, four levels up: go
// test runs a package's tests in that package's directory.
func buildAuthorizer() (string, error) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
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
