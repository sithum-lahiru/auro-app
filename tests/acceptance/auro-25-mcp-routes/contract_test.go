//go:build acceptance

package mcproutes

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The vendored copy of agentgateway's ext_mcp.proto, and the README beside it,
// under the repository's root.
const (
	vendoredProto  = "third_party/agentgateway/ext_mcp.proto"
	vendoredReadme = "third_party/agentgateway/README.md"
)

// pinnedSHA256 is the copy's sha256, as design.md pins it: the same at v1.7.0
// and at commit 1e0c75efc930187fb6048ac5c05fe7b62b787352.
const pinnedSHA256 = "4ba750cca44e9ba68de2ad04e6d507b67f44b1728f09840b78d9e32f3f563584"

// sha256Value is a sha256 written in hex: 64 hex digits, not part of a longer
// word. A 40-digit commit hash doesn't match.
var sha256Value = regexp.MustCompile(`\b[0-9A-Fa-f]{64}\b`)

// The generated contract, the adapter, the one package that may import it, and
// the domain package the rule exists for (design.md, ADR-009).
const (
	contractPkg = module + "/internal/generated/extmcppb"
	adapterPkg  = module + "/internal/extmcp"
	domainPkg   = module + "/internal/toolaccess"
)

// Requirement: The ExtMCP contract is vendored and generated.
//
// Scenario: the copy matches its recorded hash.
func TestTheCopyMatchesItsRecordedHash(t *testing.T) {
	sum := sha256.Sum256(readFile(t, vendoredProto))
	if got := hex.EncodeToString(sum[:]); got != pinnedSHA256 {
		t.Errorf("%s's sha256 is %s, want %s, the sha256 pinned in design.md, so the copy isn't verbatim",
			vendoredProto, got, pinnedSHA256)
	}

	recorded := sha256Value.FindAllString(string(readFile(t, vendoredReadme)), -1)
	if len(recorded) == 0 {
		t.Fatalf("%s records no sha256, want it to record %s", vendoredReadme, pinnedSHA256)
	}
	for _, value := range recorded {
		if strings.ToLower(value) != pinnedSHA256 {
			t.Errorf("%s records the sha256 %s, want only %s", vendoredReadme, value, pinnedSHA256)
		}
	}
}

// Requirement: The ExtMCP contract is vendored and generated.
//
// Scenario: only the adapter imports the contract.
func TestOnlyTheAdapterImportsTheContract(t *testing.T) {
	deps := internalDeps(t)

	t.Run("no other package under internal depends on the contract", func(t *testing.T) {
		var checked []string
		for _, pkg := range slices.Sorted(maps.Keys(deps)) {
			if pkg == adapterPkg || pkg == contractPkg {
				continue
			}
			checked = append(checked, pkg)
			if slices.Contains(deps[pkg], contractPkg) {
				t.Errorf("%s depends on %s, want only %s to (ADR-009)", pkg, contractPkg, adapterPkg)
			}
		}
		if !slices.Contains(checked, domainPkg) {
			t.Errorf("go list ./internal/... doesn't list %s, so the domain package wasn't checked", domainPkg)
		}
	})

	t.Run("the adapter depends on the contract", func(t *testing.T) {
		adapterDeps, ok := deps[adapterPkg]
		if !ok {
			t.Fatalf("go list ./internal/... doesn't list %s", adapterPkg)
		}
		if !slices.Contains(adapterDeps, contractPkg) {
			t.Errorf("%s doesn't depend on %s, want it to implement ExtMcpServer from it", adapterPkg, contractPkg)
		}
	})
}
