package db_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/db"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

func TestDB(t *testing.T) {
	d := dbtest.New(t)

	t.Run("the bootstrap runs twice", func(t *testing.T) {
		if err := db.Bootstrap(t.Context(), d.URL); err != nil {
			t.Fatal(err)
		}
		rows, err := d.Pool.Query(t.Context(),
			`SELECT rolname::text FROM pg_roles WHERE rolname LIKE 'auro\_%' AND NOT rolcanlogin ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		roles, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"auro_authorizer", "auro_migrate", "auro_registry"}; !slices.Equal(roles, want) {
			t.Errorf("roles are %v, want %v", roles, want)
		}
		var owner string
		if err := d.Pool.QueryRow(t.Context(),
			`SELECT pg_get_userbyid(nspowner)::text FROM pg_namespace WHERE nspname = 'goose'`).Scan(&owner); err != nil {
			t.Fatal(err)
		}
		if owner != "auro_migrate" {
			t.Errorf("the goose schema is owned by %s", owner)
		}
	})

	t.Run("migrating again finds nothing to run", func(t *testing.T) {
		if err := db.Migrate(t.Context(), d.URL); err != nil {
			t.Fatal(err)
		}
	})

	// Default privileges only cover what auro_migrate creates, so from the first
	// migration on this fails if Migrate stops setting the role.
	t.Run("every object belongs to auro_migrate", func(t *testing.T) {
		rows, err := d.Pool.Query(t.Context(), `
			WITH ours AS (
			  SELECT oid, nspname::text AS name, nspowner FROM pg_namespace
			  WHERE nspname NOT LIKE 'pg\_%' AND nspname NOT IN ('information_schema', 'public'))
			SELECT name FROM ours WHERE nspowner <> 'auro_migrate'::regrole
			UNION ALL
			SELECT name || '.' || relname FROM pg_class JOIN ours ON ours.oid = relnamespace
			WHERE relowner <> 'auro_migrate'::regrole
			UNION ALL
			SELECT name || '.' || proname FROM pg_proc JOIN ours ON ours.oid = pronamespace
			WHERE proowner <> 'auro_migrate'::regrole`)
		if err != nil {
			t.Fatal(err)
		}
		others, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(others) > 0 {
			t.Errorf("not owned by auro_migrate: %v", others)
		}
	})

	t.Run("AsRole sets the role and rolls back", func(t *testing.T) {
		err := d.AsRole(t, "auro_migrate", func(tx pgx.Tx) error {
			var user string
			if err := tx.QueryRow(t.Context(), "SELECT current_user::text").Scan(&user); err != nil {
				return err
			}
			if user != "auro_migrate" {
				return fmt.Errorf("current_user is %s", user)
			}
			_, err := tx.Exec(t.Context(), "CREATE SCHEMA dbtest_rolled_back")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		var left int
		if err := d.Pool.QueryRow(t.Context(),
			`SELECT count(*) FROM pg_namespace WHERE nspname = 'dbtest_rolled_back'`).Scan(&left); err != nil {
			t.Fatal(err)
		}
		if left != 0 {
			t.Error("the schema outlived AsRole's transaction")
		}
	})

	// Here so a change to the seed alone runs a test, and so every Down after this
	// meets tables that hold rows.
	t.Run("the Northwind seed loads", func(t *testing.T) {
		d.Seed(t)

		// The Authorizer refuses a ruleset with a resource that has no residency
		// or no coverage (AURO-19), so what Connect reads in Microsoft 365 has both.
		wantCount(t, d, `
			SELECT count(*) FROM registry.resource
			WHERE key IN ('northwind-m365', 'policy-library', 'northwind-sharepoint', 'northwind-onedrive')
			  AND residency IS NOT NULL AND coverage IS NOT NULL`, 4)

		// The data-model delta's "the seed loads", which AURO-67's locked copy
		// predates: northwind-access is Northwind's own.
		for _, table := range []string{`registry.principal`, `registry.principal_identity`, `registry."group"`,
			`registry.group_member`, `registry.resource`} {
			wantStrings(t, d, `SELECT DISTINCT source::text FROM `+table, "seeded")
		}
		wantStrings(t, d, `
			SELECT DISTINCT p.key || ' ' || p.origin || ', its rules ' || r.origin
			FROM registry.rule r
			LEFT JOIN registry.policy_rule pr ON pr.rule_id = r.id
			LEFT JOIN registry.policy p ON p.id = pr.policy_id
			ORDER BY 1`,
			"approved-models auro_default, its rules auro_default", "northwind-access custom, its rules custom",
			"privacy-act-starter auro_default, its rules auro_default")
		wantStrings(t, d, `SELECT DISTINCT entry_point::text FROM decisions.decision ORDER BY 1`, "connect", "gateway", "hook")
		wantStrings(t, d, `SELECT DISTINCT 'pending' FROM decisions.decision WHERE result = 'pending'`, "pending")

		// Every seeded decision and approval names the policy that holds its
		// rule, by id and in the reason, and the apply counts what it applied.
		// The reason names it by its name, or by its key as the Authorizer does
		// (AURO-185's residency deny).
		wantStrings(t, d, `
			SELECT d.id::text FROM decisions.decision d, jsonb_array_elements(d.matched) m
			WHERE NOT EXISTS (SELECT FROM registry.policy_rule pr
			                  WHERE pr.rule_id = (m->>'rule_id')::uuid AND pr.policy_id = (m->>'policy_id')::uuid)
			UNION
			SELECT d.id::text FROM decisions.decision d
			WHERE d.winning_rule_id IS NOT NULL AND NOT EXISTS (
			  SELECT FROM registry.policy_rule pr JOIN registry.policy p ON p.id = pr.policy_id
			  WHERE pr.rule_id = d.winning_rule_id AND p.id = d.winning_policy_id
				    AND (d.reason LIKE '% in %' || p.name || '%' OR d.reason LIKE '% in %' || p.key || '%'))
			UNION
			SELECT a.id::text FROM approvals.approval a
			WHERE NOT EXISTS (SELECT FROM registry.policy_rule pr WHERE pr.rule_id = a.rule_id AND pr.policy_id = a.policy_id)`)
		wantStrings(t, d, `
			SELECT (summary = jsonb_build_object('rules', (SELECT count(*) FROM registry.rule),
			                                     'policies', (SELECT count(*) FROM registry.policy)))::text
			FROM registry.apply`, "true")
	})

	t.Run("seeded rows land in a real partition", func(t *testing.T) {
		wantStrings(t, d, `SELECT DISTINCT 'some' FROM decisions.decision`, "some")
		wantCount(t, d, `SELECT count(*) FROM decisions.decision_default`, 0)
	})

	t.Run("the issuer varies by environment", func(t *testing.T) {
		const issuer = "https://auth.example.test/realms/auro"
		other := dbtest.New(t)
		if _, err := other.Pool.Exec(t.Context(), `
			DO $$
			BEGIN
			  EXECUTE format('ALTER DATABASE %I SET auro.seed_issuer = %L', current_database(), 'https://auth.example.test/realms/auro');
			END
			$$`); err != nil {
			t.Fatal(err)
		}
		other.Seed(t)
		wantStrings(t, other, `SELECT DISTINCT issuer FROM registry.principal_identity WHERE kind = 'oidc'`, issuer)
	})

	// Dropping a schema drops its grants and default privileges with it, so a Down
	// that misses a revoke only shows while the first migration's schemas remain.
	t.Run("stepping down to the schemas leaves no grants", func(t *testing.T) {
		var first int64
		if err := d.Pool.QueryRow(t.Context(),
			`SELECT min(version_id) FROM goose.goose_db_version WHERE version_id > 0`).Scan(&first); err != nil {
			t.Fatal(err)
		}
		if err := db.MigrateDownTo(t.Context(), d.URL, first); err != nil {
			t.Fatal(err)
		}
		wantCount(t, d, `SELECT count(*) FROM pg_default_acl`, 0)
		wantCount(t, d, `SELECT count(*) FROM pg_namespace, pg_roles
			WHERE nspname NOT LIKE 'pg\_%' AND nspname NOT IN ('information_schema', 'public')
			AND rolname IN ('auro_registry', 'auro_authorizer')
			AND has_schema_privilege(pg_roles.oid, pg_namespace.oid, 'USAGE')`, 0)
		if err := db.Migrate(t.Context(), d.URL); err != nil {
			t.Fatal(err)
		}
	})

	// Last, because it takes the database down to nothing and back up.
	t.Run("migrations reverse and run again", func(t *testing.T) {
		const ours = `SELECT count(*) FROM pg_namespace
			WHERE nspname NOT LIKE 'pg\_%' AND nspname NOT IN ('information_schema', 'public', 'goose')`
		if err := db.MigrateDownTo(t.Context(), d.URL, 0); err != nil {
			t.Fatal(err)
		}
		wantCount(t, d, ours, 0)
		wantCount(t, d, `SELECT count(*) FROM pg_type WHERE typtype = 'e'`, 0)
		if err := db.Migrate(t.Context(), d.URL); err != nil {
			t.Fatal(err)
		}
		wantCount(t, d, ours, 8)
	})
}

func wantCount(t *testing.T, d *dbtest.DB, sql string, want int) {
	t.Helper()
	var got int
	if err := d.Pool.QueryRow(t.Context(), sql).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got %d, want %d: %s", got, want, sql)
	}
}

// wantStrings wants sql's one text column to be exactly want, row for row, so
// an empty table never passes.
func wantStrings(t *testing.T, d *dbtest.DB, sql string, want ...string) {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q: %s", got, want, sql)
	}
}

// seedWith seeds a new database with the auro.seed_microsoft_* settings, and
// answers the seed's error.
func seedWith(t *testing.T, settings map[string]string) error {
	t.Helper()
	d := dbtest.New(t)
	seed, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(t.Context(), d.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	for k, v := range settings {
		if _, err := conn.Exec(t.Context(), `SELECT set_config($1, $2, false)`, "auro.seed_microsoft_"+k, v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.Exec(t.Context(), "SET ROLE auro_migrate"); err != nil {
		t.Fatal(err)
	}
	_, err = conn.PgConn().Exec(t.Context(), string(seed)).ReadAll()
	if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Detail != "" {
		return fmt.Errorf("%w; DETAIL: %s", err, pgErr.Detail) // so a test sees it
	}
	return err
}

// The seed's own messages replace Postgres's, whose DETAIL would print the
// tenant, an object id or a label id.
func TestTheSeedNamesNoMicrosoftID(t *testing.T) {
	for _, c := range []struct {
		name, people, labels, want string
	}{
		{"a people pair with its key swapped", "nw-oid-secret=maya.chen", "", "pair 1 has no seeded person key"},
		{"an object id given twice", "maya.chen=nw-oid-secret,priya.nair=nw-oid-secret", "", "already has an identity"},
		{"a labels pair swapped", "", "nw-label-a=internal,pii=nw-label-secret", "pair 2 has no data class"},
		{"a label mapped twice", "", "nw-label-secret=pii,nw-label-secret=internal", "maps one label id twice"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := seedWith(t, map[string]string{"tenant": "nw-tenant-secret", "people": c.people, "labels": c.labels})
			if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") {
				t.Errorf("the seed answered %v, want %q and no id", err, c.want)
			}
		})
	}
	t.Run("blank entries are skipped", func(t *testing.T) {
		if err := seedWith(t, map[string]string{"tenant": "nw-tenant", "people": "maya.chen=nw-oid-1,,", "labels": ",nw-label-1=pii,"}); err != nil {
			t.Errorf("the seed answered %v, want it to load", err)
		}
	})
}
