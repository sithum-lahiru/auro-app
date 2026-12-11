package db_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// AURO-146's one-off scripts for DAE and UAT: downgrade-0.1.0.sql takes the
// seed back to the packs at 0.1.0, and upgrade-0.2.0.sql forward again. The
// upgrade refuses unless the rows are the 0.1.0 seed's, so a downgrade it then
// accepts is the old seed's ruleset.
func TestTheNorthwindUpgrade(t *testing.T) {
	d := dbtest.New(t)
	// A pinned seed clock far ahead of now: each script's apply must still be
	// the newest, or decisions would keep the seed's.
	pinSeedClock(t, d, "2099-01-01T00:00:00Z")
	d.Seed(t)

	seeded := ruleset(t, d)
	history := decided(t, d)

	run := func(t *testing.T, name string) error {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", name))
		if err != nil {
			t.Fatal(err)
		}
		conn, err := pgx.Connect(t.Context(), d.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(t.Context()) }()
		return conn.PgConn().Exec(t.Context(), string(sql)).Close()
	}
	latest := func(t *testing.T) (id uuid.UUID, sha string) {
		t.Helper()
		tx, err := d.Pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(t.Context()) }()
		if id, err = registry.LatestApply(t.Context(), tx); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(t.Context(), `SELECT commit_sha FROM registry.apply WHERE id = $1`, id).Scan(&sha); err != nil {
			t.Fatal(err)
		}
		return id, sha
	}
	// Every rule and policy the script changed names its apply.
	pointsAt := func(t *testing.T, apply uuid.UUID, rules, policies int) {
		t.Helper()
		var r, p int
		if err := d.Pool.QueryRow(t.Context(), `SELECT
			(SELECT count(*) FROM registry.rule WHERE last_apply_id = $1),
			(SELECT count(*) FROM registry.policy WHERE last_apply_id = $1)`, apply).Scan(&r, &p); err != nil {
			t.Fatal(err)
		}
		if r != rules || p != policies {
			t.Errorf("%d rules and %d policies name the apply, want %d and %d", r, p, rules, policies)
		}
	}

	t.Run("the upgrade refuses the 0.2.0 seed", func(t *testing.T) {
		if err := run(t, "upgrade-0.2.0.sql"); err == nil || !strings.Contains(err.Error(), "nothing changed") {
			t.Errorf("err = %v, want a refusal", err)
		}
		if got := ruleset(t, d); got != seeded {
			t.Error("a refused upgrade changed the ruleset")
		}
	})

	// An edit that keeps a rule's key, origin and last line, so only an exact
	// check of its Cedar sees it: a grant, and a rule the scripts move.
	for _, key := range []string{"intake-agent-uses-case-tools", "case-writes-need-approval"} {
		t.Run("the downgrade refuses an edited "+key, func(t *testing.T) {
			const edit = `UPDATE registry.rule SET condition = replace(condition, '@id(', E'// edited\n@id(') WHERE key = $1`
			const undo = `UPDATE registry.rule SET condition = replace(condition, E'// edited\n@id(', '@id(') WHERE key = $1`
			if _, err := d.Pool.Exec(t.Context(), edit, key); err != nil {
				t.Fatal(err)
			}
			edited := ruleset(t, d)
			err := run(t, "downgrade-0.1.0.sql")
			if err == nil || !strings.Contains(err.Error(), "nothing changed") {
				t.Errorf("err = %v, want a refusal", err)
			}
			if ruleset(t, d) != edited {
				t.Error("a refused downgrade changed the ruleset")
			}
			if _, err := d.Pool.Exec(t.Context(), undo, key); err != nil {
				t.Fatal(err)
			}
			if got := ruleset(t, d); got != seeded {
				t.Fatal("undoing the edit did not give back the seed")
			}
		})
	}

	t.Run("the downgrade records its apply", func(t *testing.T) {
		if err := run(t, "downgrade-0.1.0.sql"); err != nil {
			t.Fatal(err)
		}
		id, sha := latest(t)
		if sha != "downgrade-0.1.0" {
			t.Errorf("LatestApply is %s, from %q, want the downgrade's", id, sha)
		}
		pointsAt(t, id, 7, 3)
		if got := decided(t, d); got != history {
			t.Error("the downgrade changed a logged decision or approval")
		}
	})

	t.Run("a second downgrade refuses", func(t *testing.T) {
		before := ruleset(t, d)
		if err := run(t, "downgrade-0.1.0.sql"); err == nil || !strings.Contains(err.Error(), "nothing changed") {
			t.Errorf("err = %v, want a refusal", err)
		}
		if ruleset(t, d) != before {
			t.Error("a refused downgrade changed the ruleset")
		}
	})

	t.Run("the upgrade gives back the seed", func(t *testing.T) {
		if err := run(t, "upgrade-0.2.0.sql"); err != nil {
			t.Fatal(err)
		}
		id, sha := latest(t)
		if sha != "upgrade-0.2.0" {
			t.Errorf("LatestApply is %s, from %q, want the upgrade's", id, sha)
		}
		pointsAt(t, id, 7, 3)
		if got := ruleset(t, d); got != seeded {
			t.Errorf("after the round trip the ruleset is\n%s\nwant the seed's\n%s", got, seeded)
		}
		if got := decided(t, d); got != history {
			t.Error("the upgrade changed a logged decision or approval")
		}
		var applies int
		if err := d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM registry.apply`).Scan(&applies); err != nil {
			t.Fatal(err)
		}
		if applies != 3 {
			t.Errorf("%d applies, want the seed's and one for each script", applies)
		}
	})

	t.Run("a second upgrade refuses", func(t *testing.T) {
		if err := run(t, "upgrade-0.2.0.sql"); err == nil || !strings.Contains(err.Error(), "nothing changed") {
			t.Errorf("err = %v, want a refusal", err)
		}
		if got := ruleset(t, d); got != seeded {
			t.Error("a refused upgrade changed the ruleset")
		}
	})
}

// ruleset is registry.rule, registry.policy and registry.policy_rule as text,
// apart from last_apply_id, which each script sets.
func ruleset(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), `SELECT concat_ws(E'\n',
		(SELECT jsonb_agg(to_jsonb(r) - 'last_apply_id' ORDER BY r.id) FROM registry.rule r),
		(SELECT jsonb_agg(to_jsonb(p) - 'last_apply_id' ORDER BY p.id) FROM registry.policy p),
		(SELECT jsonb_agg(to_jsonb(pr) ORDER BY pr.policy_id, pr.rule_id) FROM registry.policy_rule pr))`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// decided is a digest of every logged decision and approval.
func decided(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), `SELECT concat_ws(' ',
		(SELECT md5(coalesce(jsonb_agg(to_jsonb(x) ORDER BY x.id)::text, '')) FROM decisions.decision x),
		(SELECT md5(coalesce(jsonb_agg(to_jsonb(a) ORDER BY a.id)::text, '')) FROM approvals.approval a))`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// pinSeedClock sets auro.seed_now on the test database, which Seed's new
// connection reads.
func pinSeedClock(t *testing.T, d *dbtest.DB, clock string) {
	t.Helper()
	var stmt string
	if err := d.Pool.QueryRow(t.Context(),
		`SELECT format('ALTER DATABASE %I SET auro.seed_now = %L', current_database(), $1::text)`, clock).Scan(&stmt); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(t.Context(), stmt); err != nil {
		t.Fatal(err)
	}
}
