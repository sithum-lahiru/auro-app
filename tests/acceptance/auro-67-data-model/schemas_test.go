//go:build acceptance

package datamodel

import (
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const presentSchemasSQL = `SELECT nspname::text FROM pg_namespace WHERE nspname::text = ANY($1::text[]) ORDER BY 1`

const loginlessRolesSQL = `SELECT rolname::text FROM pg_roles WHERE rolname::text = ANY($1::text[]) AND NOT rolcanlogin ORDER BY 1`

const gooseSchemaSQL = `SELECT nspname::text FROM pg_namespace WHERE nspname = 'goose'`

// bootstrapStateSQL is everything the bootstrap can touch, as one line of text.
const bootstrapStateSQL = `
	SELECT concat_ws(' | ',
	  (SELECT string_agg(
	            format('%s login=%s super=%s createrole=%s createdb=%s',
	                   rolname, rolcanlogin, rolsuper, rolcreaterole, rolcreatedb),
	            ', ' ORDER BY rolname)
	   FROM pg_roles WHERE rolname LIKE 'auro\_%'),
	  (SELECT datacl::text FROM pg_database WHERE datname = current_database()),
	  (SELECT string_agg(format('%s owner=%s', nspname, pg_get_userbyid(nspowner)), ', ' ORDER BY nspname)
	   FROM pg_namespace WHERE nspname NOT LIKE 'pg\_%'),
	  (SELECT count(*)::text FROM goose.goose_db_version)
	)`

func wantContractColumns(t *testing.T, d *dbtest.DB) {
	t.Helper()
	got := allStrings(t, d, contractColumnsSQL, eightSchemas)
	want := strings.Split(strings.TrimSpace(contractColumns), "\n")
	missing, unexpected := missingFrom(want, got), missingFrom(got, want)
	if len(missing) > 0 || len(unexpected) > 0 {
		t.Fatalf("the database differs from contract.sql:\nmissing:\n  %s\nnot in the contract:\n  %s",
			strings.Join(missing, "\n  "), strings.Join(unexpected, "\n  "))
	}
}

func TestSchemasRolesAndOwnership(t *testing.T) {
	d := dbtest.New(t)

	t.Run("fresh database", func(t *testing.T) {
		wantStrings(t, "schemas", allStrings(t, d, presentSchemasSQL, eightSchemas), sorted(eightSchemas))
		wantStrings(t, "roles with rolcanlogin = false", allStrings(t, d, loginlessRolesSQL, threeRoles), sorted(threeRoles))

		wantStrings(t, "schemas owned by auro_migrate", allStrings(t, d, `
			SELECT nspname::text FROM pg_namespace
			WHERE nspname::text = ANY($1::text[]) AND pg_get_userbyid(nspowner)::text = $2
			ORDER BY 1`, eightSchemas, roleMigrate), sorted(eightSchemas))

		tables := allStrings(t, d, `
			SELECT n.nspname::text || '.' || c.relname::text || ' owner=' || pg_get_userbyid(c.relowner)::text
			FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname::text = ANY($1::text[]) AND c.relkind IN ('r', 'p')
			ORDER BY 1`, eightSchemas)
		if len(tables) < 28 {
			t.Fatalf("want at least the 28 tables of the contract, got %d", len(tables))
		}
		for _, table := range tables {
			if !strings.HasSuffix(table, " owner="+roleMigrate) {
				t.Errorf("not owned by auro_migrate: %s", table)
			}
		}

		wantStrings(t, "the goose schema", allStrings(t, d, gooseSchemaSQL), []string{"goose"})
		wantStrings(t, "tables in the goose schema", allStrings(t, d, `
			SELECT relname::text FROM pg_class
			WHERE relnamespace = 'goose'::regnamespace AND relkind IN ('r', 'p')`), []string{"goose_db_version"})
	})

	t.Run("the bootstrap runs twice", func(t *testing.T) {
		before := allStrings(t, d, bootstrapStateSQL)
		if err := db.Bootstrap(t.Context(), d.URL); err != nil {
			t.Fatalf("second bootstrap: %v", err)
		}
		wantStrings(t, "state after a second bootstrap", allStrings(t, d, bootstrapStateSQL), before)
	})

	t.Run("every table in the contract exists", func(t *testing.T) {
		wantContractColumns(t, d)
	})

	t.Run("migrations reverse", func(t *testing.T) {
		d := dbtest.New(t)
		if err := db.MigrateDownTo(t.Context(), d.URL, 0); err != nil {
			t.Fatalf("migrate down to 0: %v", err)
		}
		wantStrings(t, "schemas left", allStrings(t, d, presentSchemasSQL, eightSchemas), nil)
		wantStrings(t, "enum types left", allStrings(t, d, `SELECT typname::text FROM pg_type WHERE typtype = 'e'`), nil)
		wantStrings(t, "roles left", allStrings(t, d, loginlessRolesSQL, threeRoles), sorted(threeRoles))
		wantStrings(t, "the goose schema", allStrings(t, d, gooseSchemaSQL), []string{"goose"})
	})

	t.Run("migrations run again after reversing", func(t *testing.T) {
		d := dbtest.New(t)
		if err := db.MigrateDownTo(t.Context(), d.URL, 0); err != nil {
			t.Fatalf("migrate down to 0: %v", err)
		}
		if err := db.Migrate(t.Context(), d.URL); err != nil {
			t.Fatalf("migrate up again: %v", err)
		}
		wantStrings(t, "schemas", allStrings(t, d, presentSchemasSQL, eightSchemas), sorted(eightSchemas))
		wantContractColumns(t, d)
	})
}

func TestClosedVocabulary(t *testing.T) {
	d := dbtest.New(t)

	t.Run("a value outside the vocabulary", func(t *testing.T) {
		err := statement(t, d, roleRegistry, `
			INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
			VALUES ($1, 'robot', 'robot:northwind', 'declared', 'active', now(), now())`, newID())
		pgErr := wantCode(t, err, codeInvalidEnumValue)
		if !strings.Contains(pgErr.Message, "invalid input value for enum") {
			t.Fatalf("want an invalid enum value error, got: %s", pgErr.Message)
		}
	})

	t.Run("the values are the contract's", func(t *testing.T) {
		var names []string
		for _, enum := range contractEnums {
			t.Run(enum.name, func(t *testing.T) {
				wantStrings(t, enum.name, allStrings(t, d, `
					SELECT enumlabel::text FROM pg_enum
					WHERE enumtypid = $1::text::regtype
					ORDER BY enumsortorder`, enum.name), enum.values)
			})
			names = append(names, enum.name)
		}
		wantStrings(t, "enum types in vocab", allStrings(t, d, `
			SELECT n.nspname::text || '.' || t.typname::text
			FROM pg_type t
			JOIN pg_namespace n ON n.oid = t.typnamespace
			WHERE n.nspname = 'vocab' AND t.typtype = 'e'
			ORDER BY 1`), sorted(names))
	})
}
