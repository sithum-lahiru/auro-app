//go:build acceptance

package cedarevaluator

import (
	"context"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// secondPolicy is a valid Cedar policy appended to a rule's condition, so the
// condition holds two. Its @id doesn't contain the row's key, so naming the row
// can't pass by naming this one.
const secondPolicy = `

@id("second-policy")
@rule("A second policy in the same condition.")
permit (principal, action == Action::"invoke", resource is model);
`

// keep puts one column of a row back as the seed had it when the subtest ends,
// and checks the whole row is back, so the next change starts from the seed.
func keep(t *testing.T, d *dbtest.DB, table, key, column string) {
	t.Helper()
	before, err := rowJSON(t.Context(), d, table, key)
	if err != nil {
		t.Fatalf("setup: read %s %s: %v", table, key, err)
	}
	t.Cleanup(func() {
		ctx := context.Background() // the test's context has ended by now
		_, err := d.Pool.Exec(ctx, `
			UPDATE `+table+` r SET `+column+` = j.`+column+`
			FROM jsonb_populate_record(NULL::`+table+`, $2::jsonb) j
			WHERE r.key = $1`, key, before)
		if err != nil {
			t.Errorf("put %s %s's %s back: %v", table, key, column, err)
			return
		}
		if after, err := rowJSON(ctx, d, table, key); err != nil || after != before {
			t.Errorf("%s %s is not back as the seed had it (%v), so later refusals may not be their own:\nbefore %s\n after %s",
				table, key, err, before, after)
		}
	})
}

// Requirement: The loader refuses a bad ruleset whole.
func TestTheLoaderRefusesABadRulesetWhole(t *testing.T) {
	t.Run("a refused ruleset", func(t *testing.T) {
		e := newEnv(t)
		if out := e.runNorthwind(t); out.code != 0 {
			t.Fatalf("the unchanged seed: authorizer -cases exited %d, want 0, so that each refusal below is its change's\nstderr:\n%s",
				out.code, out.stderr)
		}

		refusals := []struct {
			name   string
			names  []string // stderr names at least one of these keys
			change func(t *testing.T, d *dbtest.DB)
		}{
			{
				name:  `a rule's condition names data_class::"pi"`,
				names: []string{"no-pii-export-by-vendor-agents"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", "no-pii-export-by-vendor-agents", "condition")
					editRule(t, d, "no-pii-export-by-vendor-agents", `data_class::"pii"`, `data_class::"pi"`)
				},
			},
			{
				name:  "case-writes-need-approval loses @approvers",
				names: []string{"case-writes-need-approval"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", "case-writes-need-approval", "condition")
					editRule(t, d, "case-writes-need-approval", `@approvers\(\s*"[^"]*"\s*\)`, ``)
				},
			},
			{
				name:  "the route's @route_to names model-q",
				names: []string{routeRule},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", routeRule, "condition")
					editRule(t, d, routeRule, routeToPattern, `@route_to("model-q")`)
				},
			},
			{
				name:  "applicant-files loses its system",
				names: []string{"applicant-files"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.resource", "applicant-files", "system_id")
					execOne(t, d, `
						UPDATE registry.resource SET system_id = NULL
						WHERE type = 'data_source' AND key = 'applicant-files' AND system_id IS NOT NULL`)
				},
			},
			{
				name:  "model-x loses its residency",
				names: []string{"model-x"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.resource", "model-x", "residency")
					execOne(t, d, `
						UPDATE registry.resource SET residency = NULL
						WHERE type = 'model' AND key = 'model-x' AND residency IS NOT NULL`)
				},
			},
			{
				name:  `case-writes-need-approval's @expires is "0s"`,
				names: []string{"case-writes-need-approval"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", "case-writes-need-approval", "condition")
					editRule(t, d, "case-writes-need-approval", `@expires\(\s*"[^"]*"\s*\)`, `@expires("0s")`)
				},
			},
			{
				name:  `case-writes-need-approval's @expires is "-1h"`,
				names: []string{"case-writes-need-approval"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", "case-writes-need-approval", "condition")
					editRule(t, d, "case-writes-need-approval", `@expires\(\s*"[^"]*"\s*\)`, `@expires("-1h")`)
				},
			},
			{
				name: `a second rule's condition carries @id("case-writes-need-approval")`,
				// Either key is the rule's: the row whose @id isn't its key, or
				// the @id it repeats.
				names: []string{"no-pii-export-by-vendor-agents", "case-writes-need-approval"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", "no-pii-export-by-vendor-agents", "condition")
					editRule(t, d, "no-pii-export-by-vendor-agents",
						`@id\(\s*"no-pii-export-by-vendor-agents"\s*\)`, `@id("case-writes-need-approval")`)
				},
			},
			{
				name:  "model-approval's condition holds a second policy after its own",
				names: []string{"model-approval"},
				change: func(t *testing.T, d *dbtest.DB) {
					keep(t, d, "registry.rule", "model-approval", "condition")
					ruleCondition(t, d, "model-approval")
					execOne(t, d, `UPDATE registry.rule SET condition = condition || $1 WHERE key = 'model-approval'`,
						secondPolicy)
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
				named := false
				for _, key := range r.names {
					if strings.Contains(out.stderr, key) {
						named = true
					}
				}
				if !named {
					t.Errorf("stderr doesn't name %s, want the rule key or the resource key:\n%s",
						strings.Join(r.names, " or "), out.stderr)
				}
			})
		}
	})
}
