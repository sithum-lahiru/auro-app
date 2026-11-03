//go:build acceptance

package datamodel

import (
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// wantEveryRow fails on an empty table too, so "every row" can't pass on no rows.
func wantEveryRow(t *testing.T, d *dbtest.DB, table, condition string) {
	t.Helper()
	total := countRows(t, d, "SELECT count(*) FROM "+table)
	if total == 0 {
		t.Errorf("%s is empty after the seed", table)
	}
	if matching := countRows(t, d, "SELECT count(*) FROM "+table+" WHERE "+condition); matching != total {
		t.Errorf("%s: %d of %d rows have %s", table, matching, total, condition)
	}
}

func TestASeededLaptop(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)

	t.Run("the seed loads", func(t *testing.T) {
		for _, table := range []string{
			`registry.principal`,
			`registry.principal_identity`,
			`registry."group"`,
			`registry.group_member`,
			`registry.resource`,
		} {
			wantEveryRow(t, d, table, `source = 'seeded'`)
		}
		for _, table := range []string{`registry.rule`, `registry.policy`} {
			wantEveryRow(t, d, table, `origin = 'auro_default'`)
		}

		wantStrings(t, "entry points in the log", allStrings(t, d, `
			SELECT DISTINCT entry_point::text FROM decisions.decision ORDER BY 1`),
			[]string{"connect", "gateway", "hook"})
		if countRows(t, d, `SELECT count(*) FROM decisions.decision WHERE result = 'pending'`) == 0 {
			t.Error("no decision with result = 'pending'")
		}
	})

	t.Run("seeded rows land in a real partition", func(t *testing.T) {
		if countRows(t, d, `SELECT count(*) FROM decisions.decision`) == 0 {
			t.Fatal("the seed wrote no decisions, so an empty default partition proves nothing")
		}
		if n := countRows(t, d, `SELECT count(*) FROM decisions.decision_default`); n != 0 {
			t.Fatalf("want decisions.decision_default empty, it holds %d rows", n)
		}
	})

	t.Run("the issuer varies by environment", func(t *testing.T) {
		const issuer = "https://auth.example.test/realms/auro"
		d := dbtest.New(t)
		mustExec(t, d, `
			DO $$
			BEGIN
			  EXECUTE format('ALTER DATABASE %I SET auro.seed_issuer = %L',
			                 current_database(), 'https://auth.example.test/realms/auro');
			END
			$$`)
		d.Seed(t)

		total := countRows(t, d, `SELECT count(*) FROM registry.principal_identity WHERE kind = 'oidc'`)
		if total == 0 {
			t.Fatal("the seed wrote no oidc identities")
		}
		matching := countRows(t, d, `
			SELECT count(*) FROM registry.principal_identity
			WHERE kind = 'oidc' AND issuer = $1`, issuer)
		if matching != total {
			t.Fatalf("%d of %d oidc identities have the issuer %s", matching, total, issuer)
		}
	})
}
