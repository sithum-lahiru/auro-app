//go:build acceptance

// Package datamodel holds the locked acceptance tests of AURO-193's data-model
// delta, written from the plan before any code exists (ADR-007, ADR-008). They
// read the catalogue and run migrations on dbtest databases, as AURO-67's locked
// tests do, and use only names already on develop (internal/db and its dbtest),
// so they compile before the change and verify its migration from group 1
// (tasks.md, 1.2).
//
// The Test is the delta's one requirement, and each subtest one of its
// scenarios, by name.
package datamodel

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// seedIssuer is the fictional issuer the seed puts its people under, as AURO-28's
// locked tests set it.
const seedIssuer = "https://id.northwind.test/realms/auro"

// column is the one this change adds.
const column = "update_sent_at"

// Requirement: A card's update is recorded on its notification.
func TestACardsUpdateIsRecordedOnItsNotification(t *testing.T) {
	t.Run("the column", func(t *testing.T) {
		d := dbtest.New(t)
		var dataType, nullable string
		var def *string
		err := d.Pool.QueryRow(t.Context(), `
			SELECT data_type::text, is_nullable::text, column_default::text
			FROM information_schema.columns
			WHERE table_schema = 'approvals' AND table_name = 'notification' AND column_name = $1::text`,
			column).Scan(&dataType, &nullable, &def)
		if errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("approvals.notification has no %s", column)
		}
		if err != nil {
			t.Fatalf("read approvals.notification.%s: %v", column, err)
		}
		if dataType != "timestamp with time zone" {
			t.Errorf("%s is %s, want timestamp with time zone", column, dataType)
		}
		if nullable != "YES" {
			t.Errorf("%s has is_nullable %s, want YES", column, nullable)
		}
		if def != nil {
			t.Errorf("%s has the default %s, want none", column, *def)
		}
	})

	t.Run("rows from before", func(t *testing.T) {
		ctx := t.Context()
		d := dbtest.New(t)
		setSeedIssuer(t, d, seedIssuer)
		d.Seed(t)
		if !hasColumn(t, d) {
			t.Fatalf("setup: the migrated database has no approvals.notification.%s, so this change's migration isn't there", column)
		}

		// The version before this change: reverse one migration at a time, newest
		// first, until the column is gone. The seed was loaded on the full schema,
		// which seed.sql is written for, and every later migration reverses before
		// this change's does.
		versions := appliedVersions(t, d)
		for i := 0; hasColumn(t, d); i++ {
			if i+1 >= len(versions) {
				t.Fatalf("setup: reversing every migration down to %d left approvals.notification.%s in place", versions[i], column)
			}
			if err := db.MigrateDownTo(ctx, d.URL, versions[i+1]); err != nil {
				t.Fatalf("setup: migrate down to %d: %v", versions[i+1], err)
			}
		}
		before := notificationRows(t, d)
		if len(before) == 0 {
			t.Fatal("setup: the seed leaves no approvals.notification row at the version before this change, so there is nothing to check")
		}

		// This change's migration runs, with any written after it.
		if err := db.Migrate(ctx, d.URL); err != nil {
			t.Fatalf("migrate up again: %v", err)
		}
		if !hasColumn(t, d) {
			t.Fatalf("after migrating up, approvals.notification has no %s", column)
		}

		var set int
		if err := d.Pool.QueryRow(ctx, `
			SELECT count(*) FROM approvals.notification WHERE update_sent_at IS NOT NULL`).Scan(&set); err != nil {
			t.Fatalf("count the rows with %s: %v", column, err)
		}
		if set != 0 {
			t.Errorf("%d approvals.notification rows have %s set, want every row null", set, column)
		}

		after := notificationRows(t, d)
		if len(after) != len(before) {
			t.Errorf("approvals.notification holds %d rows after the migration, want the %d it held before", len(after), len(before))
		}
		for _, id := range slices.Sorted(maps.Keys(before)) {
			was := before[id]
			now, ok := after[id]
			if !ok {
				t.Errorf("approvals.notification row %s is gone after the migration", id)
				continue
			}
			for _, name := range slices.Sorted(maps.Keys(was)) {
				if !reflect.DeepEqual(was[name], now[name]) {
					t.Errorf("approvals.notification row %s's %s changed from %v to %v", id, name, was[name], now[name])
				}
			}
		}
	})
}

// hasColumn reports whether approvals.notification has update_sent_at.
func hasColumn(t *testing.T, d *dbtest.DB) bool {
	t.Helper()
	var found bool
	err := d.Pool.QueryRow(t.Context(), `
		SELECT EXISTS (
		  SELECT FROM information_schema.columns
		  WHERE table_schema = 'approvals' AND table_name = 'notification' AND column_name = $1::text)`,
		column).Scan(&found)
	if err != nil {
		t.Fatalf("read approvals.notification's columns: %v", err)
	}
	return found
}

// appliedVersions are the migrations goose has applied, newest first.
func appliedVersions(t *testing.T, d *dbtest.DB) []int64 {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT DISTINCT version_id FROM goose.goose_db_version
		WHERE is_applied AND version_id > 0
		ORDER BY version_id DESC`)
	if err != nil {
		t.Fatalf("read goose's versions: %v", err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatalf("read goose's versions: %v", err)
	}
	if len(versions) == 0 {
		t.Fatal("setup: goose has applied no migration")
	}
	return versions
}

// notificationRows are every approvals.notification row, by id, each as its
// columns' values in JSON.
func notificationRows(t *testing.T, d *dbtest.DB) map[string]map[string]any {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT n.id::text, to_jsonb(n)::text FROM approvals.notification n`)
	if err != nil {
		t.Fatalf("read approvals.notification: %v", err)
	}
	type row struct{ id, columns string }
	read, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var out row
		err := r.Scan(&out.id, &out.columns)
		return out, err
	})
	if err != nil {
		t.Fatalf("read approvals.notification: %v", err)
	}
	out := make(map[string]map[string]any, len(read))
	for _, r := range read {
		var columns map[string]any
		if err := json.Unmarshal([]byte(r.columns), &columns); err != nil {
			t.Fatalf("approvals.notification row %s as JSON: %v", r.id, err)
		}
		out[r.id] = columns
	}
	return out
}

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	return s
}

// setSeedIssuer makes the Northwind seed put its people under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = '`+
		strings.ReplaceAll(issuer, "'", "''")+`'`)
}
