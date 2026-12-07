//go:build acceptance

// Package datamodel holds the locked acceptance tests of AURO-238's data-model
// delta, written from the plan before any code exists (ADR-007, ADR-008). They
// read the catalogue, run migrations and load the Northwind seed on dbtest
// databases, as AURO-193's locked data-model tests do, and open an approval
// through approvals.Open as auro_authorizer, as AURO-28's locked tests do. They
// use only names already on develop, so they compile before the change and
// verify group 1 (tasks.md, 1.2 to 1.4).
//
// The Test is the delta's one requirement, and each subtest one of its
// scenarios, by name. Each subtest has a database of its own.
package datamodel

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// seedIssuer is the fictional issuer the seed puts its people under, as AURO-28's
// locked tests set it.
const seedIssuer = "https://id.northwind.test/realms/auro"

// column is the one this change adds to approvals.approval.
const column = "approver_group_id"

// keyFinanceLeads is the gate's @approvers group in the seed and in scene 4.
const keyFinanceLeads = "finance-leads"

const roleAuthorizer = "auro_authorizer"

// Requirement: An approval records its approver group.
func TestAnApprovalRecordsItsApproverGroup(t *testing.T) {
	t.Run("the column", func(t *testing.T) {
		d := dbtest.New(t)
		var dataType, nullable string
		var def *string
		err := d.Pool.QueryRow(t.Context(), `
			SELECT data_type::text, is_nullable::text, column_default::text
			FROM information_schema.columns
			WHERE table_schema = 'approvals' AND table_name = 'approval' AND column_name = $1::text`,
			column).Scan(&dataType, &nullable, &def)
		if errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("approvals.approval has no %s", column)
		}
		if err != nil {
			t.Fatalf("read approvals.approval.%s: %v", column, err)
		}
		if dataType != "uuid" {
			t.Errorf("%s is %s, want uuid", column, dataType)
		}
		if nullable != "YES" {
			t.Errorf("%s has is_nullable %s, want YES", column, nullable)
		}
		if def != nil {
			t.Errorf("%s has the default %s, want none", column, *def)
		}

		// A foreign key on that one column alone, to registry."group"(id) alone.
		var keys int
		err = d.Pool.QueryRow(t.Context(), `
			SELECT count(*)
			FROM pg_constraint c
			WHERE c.contype = 'f'
			  AND c.conrelid = 'approvals.approval'::regclass
			  AND c.confrelid = 'registry."group"'::regclass
			  AND c.conkey = ARRAY[(
			        SELECT attnum FROM pg_attribute
			        WHERE attrelid = 'approvals.approval'::regclass AND attname = $1::text)]::int2[]
			  AND c.confkey = ARRAY[(
			        SELECT attnum FROM pg_attribute
			        WHERE attrelid = 'registry."group"'::regclass AND attname = 'id')]::int2[]`,
			column).Scan(&keys)
		if err != nil {
			t.Fatalf("read approvals.approval's foreign keys: %v", err)
		}
		if keys != 1 {
			t.Errorf("approvals.approval has %d foreign keys from %s to registry.\"group\"(id), want one", keys, column)
		}
	})

	t.Run("rows from before", func(t *testing.T) {
		ctx := t.Context()
		d := dbtest.New(t)
		setSeedIssuer(t, d, seedIssuer)
		d.Seed(t)
		if !hasColumn(t, d) {
			t.Fatalf("setup: the migrated database has no approvals.approval.%s, so this change's migration isn't there", column)
		}

		// The version before this change: reverse one migration at a time, newest
		// first, until the column is gone. The seed was loaded on the full schema,
		// which seed.sql is written for, and every later migration reverses before
		// this change's does.
		versions := appliedVersions(t, d)
		for i := 0; hasColumn(t, d); i++ {
			if i+1 >= len(versions) {
				t.Fatalf("setup: reversing every migration down to %d left approvals.approval.%s in place", versions[i], column)
			}
			if err := db.MigrateDownTo(ctx, d.URL, versions[i+1]); err != nil {
				t.Fatalf("setup: migrate down to %d: %v", versions[i+1], err)
			}
		}
		before := approvalRows(t, d)
		if len(before) == 0 {
			t.Fatal("setup: the seed leaves no approvals.approval row at the version before this change, so there is nothing to check")
		}

		// This change's migration runs, with any written after it.
		if err := db.Migrate(ctx, d.URL); err != nil {
			t.Fatalf("migrate up again: %v", err)
		}
		if !hasColumn(t, d) {
			t.Fatalf("after migrating up, approvals.approval has no %s", column)
		}

		var set int
		if err := d.Pool.QueryRow(ctx, `
			SELECT count(*) FROM approvals.approval WHERE approver_group_id IS NOT NULL`).Scan(&set); err != nil {
			t.Fatalf("count the rows with %s: %v", column, err)
		}
		if set != 0 {
			t.Errorf("%d approvals.approval rows have %s set, want every row null", set, column)
		}

		after := approvalRows(t, d)
		if len(after) != len(before) {
			t.Errorf("approvals.approval holds %d rows after the migration, want the %d it held before", len(after), len(before))
		}
		for _, id := range slices.Sorted(maps.Keys(before)) {
			was := before[id]
			now, ok := after[id]
			if !ok {
				t.Errorf("approvals.approval row %s is gone after the migration", id)
				continue
			}
			for _, name := range slices.Sorted(maps.Keys(was)) {
				if !reflect.DeepEqual(was[name], now[name]) {
					t.Errorf("approvals.approval row %s's %s changed from %v to %v", id, name, was[name], now[name])
				}
			}
		}
	})

	t.Run("Open sets it", func(t *testing.T) {
		ctx := t.Context()
		d := seededDB(t)
		o := sceneFour(t, d)

		tx, err := d.Pool.Begin(ctx)
		if err != nil {
			t.Fatalf("setup: begin Open's transaction: %v", err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleAuthorizer); err != nil {
			t.Fatalf("setup: set the role to %s: %v", roleAuthorizer, err)
		}
		if err := approvals.Open(ctx, tx, o); err != nil {
			t.Fatalf("Open with Approvers %s, as %s: %v", keyFinanceLeads, roleAuthorizer, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit Open's transaction: %v", err)
		}

		want := queryString(t, d, `SELECT id::text FROM registry."group" WHERE key = $1::text`, keyFinanceLeads)
		var got *string
		if err := d.Pool.QueryRow(ctx, `
			SELECT approver_group_id::text FROM approvals.approval WHERE id = $1::uuid`, o.ID.String()).Scan(&got); err != nil {
			t.Fatalf("read approval %s's %s: %v", o.ID, column, err)
		}
		switch {
		case got == nil:
			t.Errorf("the approval Open wrote has %s null, want %s's id, %s", column, keyFinanceLeads, want)
		case !strings.EqualFold(*got, want):
			t.Errorf("the approval Open wrote has %s %s, want %s's id, %s", column, *got, keyFinanceLeads, want)
		}
	})

	t.Run("the seed", func(t *testing.T) {
		d := seededDB(t)
		want := queryString(t, d, `SELECT id::text FROM registry."group" WHERE key = $1::text`, keyFinanceLeads)
		rows, err := d.Pool.Query(t.Context(), `
			SELECT id::text, approver_group_id::text FROM approvals.approval ORDER BY id`)
		if err != nil {
			t.Fatalf("read the seeded approvals' %s: %v", column, err)
		}
		type seeded struct {
			id    string
			group *string
		}
		read, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (seeded, error) {
			var s seeded
			err := r.Scan(&s.id, &s.group)
			return s, err
		})
		if err != nil {
			t.Fatalf("read the seeded approvals' %s: %v", column, err)
		}
		if len(read) == 0 {
			t.Fatal("the seed wrote no approvals.approval row, so there is nothing to check")
		}
		for _, s := range read {
			switch {
			case s.group == nil:
				t.Errorf("seeded approval %s has %s null, want %s's id, %s", s.id, column, keyFinanceLeads, want)
			case !strings.EqualFold(*s.group, want):
				t.Errorf("seeded approval %s has %s %s, want %s's id, %s", s.id, column, *s.group, keyFinanceLeads, want)
			}
		}
	})
}

// seededDB is a migrated database with the Northwind seed, its people under
// seedIssuer.
func seededDB(t *testing.T) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	setSeedIssuer(t, d, seedIssuer)
	d.Seed(t)
	return d
}

// sceneFour is scene 4's opening, as AURO-28's locked harness defines it,
// requested now, with new ids: the intake agent writes to the case system under
// case-writes-need-approval, acting for nobody, with finance-leads as its
// approvers.
func sceneFour(t *testing.T, d *dbtest.DB) approvals.Opening {
	t.Helper()
	id := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		parsed, err := uuid.Parse(queryString(t, d, sql, args...))
		if err != nil {
			t.Fatalf("setup: not an id: %v\n%s %v", err, sql, args)
		}
		return parsed
	}
	resource := id(`SELECT id::text FROM registry.resource WHERE type::text = 'system' AND key = 'case-system'`)
	pack := id(`
		SELECT p.id::text FROM registry.policy p
		JOIN registry.policy_rule pr ON pr.policy_id = p.id
		JOIN registry.rule r ON r.id = pr.rule_id
		WHERE r.key = 'case-writes-need-approval'
		ORDER BY p.key LIMIT 1`)
	return approvals.Opening{
		ID:                uuid.Must(uuid.NewV7()),
		PendingDecisionID: uuid.Must(uuid.NewV7()),
		RequestedAt:       time.Now().UTC().Truncate(time.Second),
		Approvers:         keyFinanceLeads,
		Expires:           24 * time.Hour,
		ActorID:           id(`SELECT id::text FROM registry.principal WHERE key = 'intake-agent'`),
		Action:            "write",
		ResourceID:        &resource,
		RuleID:            id(`SELECT id::text FROM registry.rule WHERE key = 'case-writes-need-approval'`),
		PolicyID:          pack,
		ApplyID:           id(`SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`),
		Reason:            "Writes to the case system need a Finance lead's approval.",
	}
}

// hasColumn reports whether approvals.approval has approver_group_id.
func hasColumn(t *testing.T, d *dbtest.DB) bool {
	t.Helper()
	var found bool
	err := d.Pool.QueryRow(t.Context(), `
		SELECT EXISTS (
		  SELECT FROM information_schema.columns
		  WHERE table_schema = 'approvals' AND table_name = 'approval' AND column_name = $1::text)`,
		column).Scan(&found)
	if err != nil {
		t.Fatalf("read approvals.approval's columns: %v", err)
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
