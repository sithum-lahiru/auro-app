//go:build acceptance

package sharedrules

import (
	"context"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// unregisteredID is a fresh id that names no principal, group or resource, as a
// target_id left behind by a deleted row would.
func unregisteredID(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	id := newUUID()
	if named := queryString(t, d, `
		SELECT (EXISTS (SELECT FROM registry.principal WHERE id = $1)
		     OR EXISTS (SELECT FROM registry."group" WHERE id = $1)
		     OR EXISTS (SELECT FROM registry.resource WHERE id = $1))::text`, id); named != "false" {
		t.Fatalf("setup: the fresh id %s names a registry row", id)
	}
	return id
}

// addRetiredGroup inserts a declared group with status retired, as an apply
// that retired it would leave it, and returns its id. It never retires a seed
// group: the starter's gates name finance-leads in @approvers, so retiring that
// could refuse the ruleset for another reason. The row is deleted when the
// subtest ends.
func addRetiredGroup(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	id := newUUID()
	mustExec(t, d, `
		INSERT INTO registry."group"
		  (id, key, display_name, source, status, last_apply_id, created_at, updated_at, retired_at)
		VALUES
		  ($1, $2, $3, 'declared', 'retired', `+latestApply+`, now(), now(), now())`,
		id, key, "Northwind "+key)
	t.Cleanup(func() {
		ctx := context.Background() // the test's context has ended by now
		if _, err := d.Pool.Exec(ctx, `DELETE FROM registry."group" WHERE id = $1`, id); err != nil {
			t.Errorf("delete the retired group %s: %v", key, err)
		}
	})
	return id
}

// withStarterScopeRow adds one scope row to the starter for the rest of the
// subtest, and when it ends takes the row out and checks the starter's scope is
// back as the seed had it, so the next refusal is its own.
func withStarterScopeRow(t *testing.T, d *dbtest.DB, add func() string) {
	t.Helper()
	before := scopeOf(t, d, starterPolicy)
	id := add()
	t.Cleanup(func() {
		ctx := context.Background() // the test's context has ended by now
		if _, err := d.Pool.Exec(ctx, `DELETE FROM registry.policy_scope WHERE id = $1`, id); err != nil {
			t.Errorf("take the scope row %s out of %s: %v", id, starterPolicy, err)
			return
		}
		if after, err := scopeOfAfter(ctx, d, starterPolicy); err != nil || after != before {
			t.Errorf("%s's scope is not back as the seed had it (%v), so later refusals may not be their own:\nbefore %q\n after %q",
				starterPolicy, err, before, after)
		}
	})
}

// Requirement: The ruleset build refuses an unknown scope.
func TestTheRulesetBuildRefusesAnUnknownScope(t *testing.T) {
	t.Run("an unknown scope value is refused", func(t *testing.T) {
		e := newEnv(t)
		if out := e.runNorthwind(t); out.code != 0 {
			t.Fatalf("the unchanged seed: authorizer -cases exited %d, want 0, so that each refusal below is its change's\nstderr:\n%s",
				out.code, out.stderr)
		}

		refusals := []struct {
			name string
			add  func(t *testing.T, d *dbtest.DB) string
		}{
			{
				name: "principal_type robot",
				add: func(t *testing.T, d *dbtest.DB) string {
					return addScopeValue(t, d, starterPolicy, "principal_type", "robot")
				},
			},
			{
				name: "data_class pi",
				add: func(t *testing.T, d *dbtest.DB) string {
					return addScopeValue(t, d, starterPolicy, "data_class", "pi")
				},
			},
			{
				name: "a group whose target_id resolves to no registered row",
				add: func(t *testing.T, d *dbtest.DB) string {
					return addScopeTarget(t, d, starterPolicy, "group", unregisteredID(t, d))
				},
			},
			{
				name: "a principal whose target_id resolves to no registered row",
				add: func(t *testing.T, d *dbtest.DB) string {
					return addScopeTarget(t, d, starterPolicy, "principal", unregisteredID(t, d))
				},
			},
			{
				name: "a resource whose target_id resolves to no registered row",
				add: func(t *testing.T, d *dbtest.DB) string {
					return addScopeTarget(t, d, starterPolicy, "resource", unregisteredID(t, d))
				},
			},
			{
				// The requirement's "such as a retired one": the row exists, but
				// the snapshot holds only active groups.
				name: "a group whose target_id names a retired group",
				add: func(t *testing.T, d *dbtest.DB) string {
					return addScopeTarget(t, d, starterPolicy, "group", addRetiredGroup(t, d, "retired-team"))
				},
			},
		}

		for _, r := range refusals {
			t.Run(r.name, func(t *testing.T) {
				withStarterScopeRow(t, e.db, func() string { return r.add(t, e.db) })
				out := e.runNorthwind(t)
				if out.code != 1 {
					t.Errorf("authorizer -cases exited %d, want 1, the ruleset refused\nstderr:\n%s", out.code, out.stderr)
				}
				if out.stdout != "" {
					t.Errorf("stdout holds %q, want nothing when the ruleset is refused", out.stdout)
				}
				if !strings.Contains(out.stderr, starterPolicy) {
					t.Errorf("stderr doesn't name %s, the policy whose scope is refused:\n%s", starterPolicy, out.stderr)
				}
			})
		}
	})

	// "an unknown scope kind is refused" is a unit test: registry.policy_scope's
	// CHECK keeps the kind team out of the registry, so only a hand-built Source
	// carries it.
}
