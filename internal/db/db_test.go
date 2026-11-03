package db_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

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
