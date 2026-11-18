//go:build acceptance

package previewmcpreload

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange registry rows with plain SQL through dbtest's Pool, the
// container's superuser, as design.md says. Every name is qualified, and the
// tables and columns are AURO-67's contract.sql. Registry keys are bare, as the
// seed's are: case-system, case-updates-need-approval. Rows a test adds are
// declared and active, which is what "registered" means (AURO-89), and carry
// the latest applied apply, as an apply would write them.

// latestApply is the latest registry.apply with status applied.
const latestApply = `(SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1)`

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

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// resourceID is the id of the resource of that type and key, failing the test
// when the seed has none.
func resourceID(t *testing.T, d *dbtest.DB, typ, key string) string {
	t.Helper()
	return queryString(t, d, `
		SELECT id::text FROM registry.resource WHERE type = $1::text::vocab.resource_type AND key = $2`, typ, key)
}

// addPublicNotices registers data_source:public-notices in system:case-system,
// holding public data, declared and active, with coverage empty and no
// attributes, so it declares no purposes.
func addPublicNotices(t *testing.T, d *dbtest.DB) {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.resource
		  (id, type, key, display_name, source, status, system_id, data_classes, residency, coverage,
		   attributes, last_apply_id, created_at, updated_at)
		VALUES
		  ($1, 'data_source', 'public-notices', 'Northwind public notices', 'declared', 'active', $2,
		   '{public}'::vocab.data_class[], 'CA', '{}', '{}', `+latestApply+`, now(), now())`,
		newUUID(), resourceID(t, d, "system", "case-system"))
}

// ruleCondition is a rule's Cedar source, failing the test when the seed has no
// rule with that key or its condition is empty.
func ruleCondition(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	condition := queryString(t, d, `SELECT coalesce(condition, '') FROM registry.rule WHERE key = $1`, key)
	if condition == "" {
		t.Fatalf("the seed's rule %s has no condition, want its Cedar source", key)
	}
	return condition
}

// editRule rewrites a rule's condition with a Postgres regular expression, and
// fails the test unless the rule exists and its text changed.
func editRule(t *testing.T, d *dbtest.DB, key, pattern, replacement string) {
	t.Helper()
	before := ruleCondition(t, d, key)
	after := queryString(t, d, `
		UPDATE registry.rule SET condition = regexp_replace(condition, $2, $3, 'g')
		WHERE key = $1 RETURNING condition`, key, pattern, replacement)
	if after == before {
		t.Fatalf("setup: the rule %s's condition has nothing matching %s:\n%s", key, pattern, before)
	}
}

// rowJSON is a whole row as text, so a test can put it back exactly as it was.
func rowJSON(ctx context.Context, d *dbtest.DB, table, key string) (string, error) {
	var row string
	err := d.Pool.QueryRow(ctx, `SELECT to_jsonb(r)::text FROM `+table+` r WHERE r.key = $1`, key).Scan(&row)
	return row, err
}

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
