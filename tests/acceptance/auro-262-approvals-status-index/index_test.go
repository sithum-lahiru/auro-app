//go:build acceptance

package approvalsstatusindex

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// Requirement: Pending approvals are indexed by age.
//
// Each subtest has a database of its own.
func TestPendingApprovalsAreIndexedByAge(t *testing.T) {
	t.Run("the index", func(t *testing.T) {
		ctx := t.Context()
		d := dbtest.New(t)

		def, ok := indexDef(t, d)
		if !ok {
			t.Fatalf("pg_indexes lists no index %s on approvals.approval", pendingIndex)
		}

		var valid, unique bool
		var predicate string
		err := d.Pool.QueryRow(ctx, `
			SELECT i.indisvalid, i.indisunique, coalesce(pg_catalog.pg_get_expr(i.indpred, i.indrelid), '')
			FROM pg_catalog.pg_index i
			WHERE i.indexrelid = to_regclass($1::text) AND i.indrelid = 'approvals.approval'::regclass`,
			"approvals."+pendingIndex).Scan(&valid, &unique, &predicate)
		if err != nil {
			t.Fatalf("read %s from pg_index: %v", pendingIndex, err)
		}
		if !valid {
			t.Errorf("%s isn't valid (pg_index.indisvalid is false): %s", pendingIndex, def)
		}
		if unique {
			t.Errorf("%s is unique, want a non-unique index: %s", pendingIndex, def)
		}

		if got, want := indexColumns(t, d), []string{"requested_at DESC", "id DESC"}; !slices.Equal(got, want) {
			t.Errorf("%s's columns are %q, want %q, in that order: %s", pendingIndex, got, want, def)
		}

		switch want := referencePredicate(t, d); {
		case predicate == "":
			t.Errorf("%s has no predicate, want %s: %s", pendingIndex, want, def)
		case predicate != want:
			t.Errorf("%s's predicate is %s, want %s, which is status = 'pending' on approvals.approval: %s",
				pendingIndex, predicate, want, def)
		}
	})

	t.Run("rows unchanged", func(t *testing.T) {
		ctx := t.Context()
		d := seededDB(t)
		if !indexExists(t, d) {
			t.Fatalf("setup: the migrated database has no %s, so this change's migration isn't there", pendingIndex)
		}

		// The version before this change: reverse one migration at a time, newest
		// first, until the index is gone. The seed was loaded on the full schema,
		// which seed.sql is written for, and every later migration reverses before
		// this change's does.
		versions := appliedVersions(t, d)
		var before int64
		for i := 0; indexExists(t, d); i++ {
			if i+1 >= len(versions) {
				t.Fatalf("setup: reversing every migration down to %d left %s in place", versions[i], pendingIndex)
			}
			if err := db.MigrateDownTo(ctx, d.URL, versions[i+1]); err != nil {
				t.Fatalf("setup: migrate down to %d: %v", versions[i+1], err)
			}
			before = versions[i+1]
		}
		was := approvalRows(t, d)
		if len(was) == 0 {
			t.Fatal("setup: the seed leaves no approvals.approval row at the version before this change, so there is nothing to check")
		}

		// This change's migration runs up, with any written after it.
		if err := db.Migrate(ctx, d.URL); err != nil {
			t.Fatalf("migrate up: %v", err)
		}
		if !indexExists(t, d) {
			t.Fatalf("after migrating up from %d, the schema approvals has no %s, so this change's up didn't run", before, pendingIndex)
		}
		wantSameRows(t, "after the up", was, approvalRows(t, d))

		// Then down, to the version before this change.
		if err := db.MigrateDownTo(ctx, d.URL, before); err != nil {
			t.Fatalf("migrate down to %d: %v", before, err)
		}
		if indexExists(t, d) {
			t.Errorf("after migrating down to %d, the version before this change, %s still exists", before, pendingIndex)
		}
		wantSameRows(t, "after the down", was, approvalRows(t, d))
	})
}

// indexColumns are approval_pending_requested's columns, in order, each as
// pg_indexes writes it: its name, then DESC for a descending column, and NULLS
// FIRST or NULLS LAST only where that isn't the direction's default. DESC alone
// is NULLS FIRST, which is what ListApprovals' ORDER BY ... DESC asks for.
func indexColumns(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT pg_catalog.pg_get_indexdef(i.indexrelid, k.n, true), i.indoption[k.n - 1]
		FROM pg_catalog.pg_index i
		CROSS JOIN LATERAL generate_series(1, i.indnatts::int) AS k(n)
		WHERE i.indexrelid = to_regclass($1::text)
		ORDER BY k.n`,
		"approvals."+pendingIndex)
	if err != nil {
		t.Fatalf("read %s's columns: %v", pendingIndex, err)
	}
	columns, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
		var name string
		var option int16
		if err := r.Scan(&name, &option); err != nil {
			return "", err
		}
		// pg_index.indoption: bit 0 is DESC, bit 1 is NULLS FIRST.
		desc, nullsFirst := option&1 != 0, option&2 != 0
		switch {
		case desc && nullsFirst:
			return name + " DESC", nil
		case desc:
			return name + " DESC NULLS LAST", nil
		case nullsFirst:
			return name + " NULLS FIRST", nil
		default:
			return name, nil
		}
	})
	if err != nil {
		t.Fatalf("read %s's columns: %v", pendingIndex, err)
	}
	return columns
}

// referencePredicate is how Postgres stores status = 'pending' as a predicate on
// approvals.approval, read from an index built for the purpose in a transaction
// that's rolled back. Comparing with it holds whatever type status has.
func referencePredicate(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	ctx := t.Context()
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("setup: begin the reference index's transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `
		CREATE INDEX auro_262_reference ON approvals.approval (id) WHERE status = 'pending'`); err != nil {
		t.Fatalf("setup: build a reference index WHERE status = 'pending': %v", err)
	}
	var want string
	if err := tx.QueryRow(ctx, `
		SELECT pg_catalog.pg_get_expr(indpred, indrelid) FROM pg_catalog.pg_index
		WHERE indexrelid = 'approvals.auro_262_reference'::regclass`).Scan(&want); err != nil {
		t.Fatalf("setup: read the reference index's predicate: %v", err)
	}
	return want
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

// approvalRows are every approvals.approval row, by id, each as its columns'
// values in JSON.
func approvalRows(t *testing.T, d *dbtest.DB) map[string]map[string]any {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT a.id::text, to_jsonb(a)::text FROM approvals.approval a`)
	if err != nil {
		t.Fatalf("read approvals.approval: %v", err)
	}
	type row struct{ id, columns string }
	read, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var out row
		err := r.Scan(&out.id, &out.columns)
		return out, err
	})
	if err != nil {
		t.Fatalf("read approvals.approval: %v", err)
	}
	out := make(map[string]map[string]any, len(read))
	for _, r := range read {
		var columns map[string]any
		if err := json.Unmarshal([]byte(r.columns), &columns); err != nil {
			t.Fatalf("approvals.approval row %s as JSON: %v", r.id, err)
		}
		out[r.id] = columns
	}
	return out
}

// wantSameRows wants now to hold every row of was, and no other, each with the
// same value in every column was had. A column a later migration adds isn't in
// was, so it isn't compared.
func wantSameRows(t *testing.T, when string, was, now map[string]map[string]any) {
	t.Helper()
	if len(now) != len(was) {
		t.Errorf("%s, approvals.approval holds %d rows, want the %d it held before", when, len(now), len(was))
	}
	for _, id := range slices.Sorted(maps.Keys(was)) {
		before := was[id]
		after, ok := now[id]
		if !ok {
			t.Errorf("%s, approvals.approval row %s is gone", when, id)
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(before)) {
			if !reflect.DeepEqual(before[name], after[name]) {
				t.Errorf("%s, approvals.approval row %s's %s changed from %v to %v", when, id, name, before[name], after[name])
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(now)) {
		if _, ok := was[id]; !ok {
			t.Errorf("%s, approvals.approval holds row %s, which wasn't there before", when, id)
		}
	}
}
