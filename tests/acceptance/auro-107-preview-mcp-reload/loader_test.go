//go:build acceptance

package previewmcpreload

import (
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// Patterns for the update gate's annotations, whatever values the seed gives
// them.
const (
	approversPattern = `@approvers\(\s*"[^"]*"\s*\)`
	expiresPattern   = `@expires\(\s*"[^"]*"\s*\)`
)

// Requirement: The loader refuses a malformed update gate.
func TestTheLoaderRefusesAMalformedUpdateGate(t *testing.T) {
	t.Run("a refused update gate", func(t *testing.T) {
		e := newEnv(t)
		if out := e.runNorthwind(t); out.code != 0 {
			t.Fatalf("the unchanged seed: authorizer -cases exited %d, want 0, so that each refusal below is its change's\nstderr:\n%s",
				out.code, out.stderr)
		}

		refusals := []struct {
			name   string
			change func(t *testing.T, d *dbtest.DB)
		}{
			{
				name: updateGate + " loses @approvers",
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", updateGate, "condition")
					editRule(t, d, updateGate, approversPattern, ``)
				},
			},
			{
				name: updateGate + `'s @expires is "0s"`,
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", updateGate, "condition")
					editRule(t, d, updateGate, expiresPattern, `@expires("0s")`)
				},
			},
			{
				name: updateGate + `'s @expires is "-1h"`,
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", updateGate, "condition")
					editRule(t, d, updateGate, expiresPattern, `@expires("-1h")`)
				},
			},
		}

		for _, r := range refusals {
			t.Run(r.name, func(t *testing.T) {
				r.change(t, e.db)
				out := e.runNorthwind(t)
				if out.code != 1 {
					t.Errorf("authorizer -cases exited %d, want 1, the ruleset refused\nstderr:\n%s", out.code, out.stderr)
				}
				if out.stdout != "" {
					t.Errorf("stdout holds %q, want nothing when the ruleset is refused", out.stdout)
				}
				if !strings.Contains(out.stderr, updateGate) {
					t.Errorf("stderr doesn't name %s, want the rule key:\n%s", updateGate, out.stderr)
				}
			})
		}
	})
}
