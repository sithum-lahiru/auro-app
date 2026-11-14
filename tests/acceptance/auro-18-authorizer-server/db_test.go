//go:build acceptance

package authorizerserver

import (
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, as
// design.md's test strategy says. Every name is qualified. A row is read as the
// JSON object to_jsonb makes of it, so a uuid, an enum, an array and a jsonb
// column each compare as what they print, and a null is nil.

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func countRows(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return n
}

func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return values
}

// jsonRows runs a query that selects one column, to_jsonb(row)::text, and decodes
// each row it returns.
func jsonRows(t *testing.T, d *dbtest.DB, sql string, args ...any) []map[string]any {
	t.Helper()
	var rows []map[string]any
	for _, text := range allStrings(t, d, sql, args...) {
		var row map[string]any
		if err := json.Unmarshal([]byte(text), &row); err != nil {
			t.Fatalf("a row is not a JSON object: %v\n%s", err, text)
		}
		rows = append(rows, row)
	}
	return rows
}

// stringAt is row's column when it holds a string, and "" when it is null.
func stringAt(row map[string]any, column string) string {
	s, _ := row[column].(string)
	return s
}

// remember notes a decision that an Authorizer on this database answered.
func (e *env) remember(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.answered = append(e.answered, id)
}

// settle waits until the log holds the row of every decision answered so far, as
// design.md's test strategy asks before a scenario says the log gained no row. A
// hook row still in the queue then can't be counted as new.
func (e *env) settle(t *testing.T) {
	t.Helper()
	e.mu.Lock()
	ids := e.answered
	e.answered = nil
	e.mu.Unlock()
	for _, id := range ids {
		if len(e.waitForRows(t, id)) == 0 {
			t.Fatalf("decision %s was answered, and %s later the log holds no row for it, so this scenario can't tell a late row from a new one",
				id, rowWait)
		}
	}
}

// decisionRows are the log's rows whose id is id, read once.
func (e *env) decisionRows(t *testing.T, id string) []map[string]any {
	t.Helper()
	return jsonRows(t, e.db, `SELECT to_jsonb(d)::text FROM decisions.decision d WHERE d.id = $1::uuid`, id)
}

// waitForRows polls the log for up to rowWait for a row whose id is id, and
// returns the rows there are.
func (e *env) waitForRows(t *testing.T, id string) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(rowWait)
	for {
		rows := e.decisionRows(t, id)
		if len(rows) > 0 || time.Now().After(deadline) {
			return rows
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// theRow wants the log to hold exactly one row with the returned decision_id
// within rowWait, and returns it.
func (e *env) theRow(t *testing.T, id string) map[string]any {
	t.Helper()
	rows := e.waitForRows(t, id)
	if len(rows) != 1 {
		t.Fatalf("the log holds %d rows with the returned decision_id %s after %s, want 1", len(rows), id, rowWait)
	}
	return rows[0]
}

func (e *env) decisionCount(t *testing.T) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM decisions.decision`)
}

func (e *env) principalCount(t *testing.T) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM registry.principal`)
}

// wantLogUnchanged waits out rowWait, in which a row written after its answer
// would land, then wants decisions.decision to hold the before rows it held.
func (e *env) wantLogUnchanged(t *testing.T, before int) {
	t.Helper()
	time.Sleep(rowWait)
	if after := e.decisionCount(t); after != before {
		t.Errorf("decisions.decision went from %d rows to %d, want no new row", before, after)
	}
}

// idByKey is the id of the one row of table whose key is key, as the seed wrote
// it. table is registry.principal, registry.resource or registry.rule.
func (e *env) idByKey(t *testing.T, table, key string) string {
	t.Helper()
	ids := allStrings(t, e.db, `SELECT id::text FROM `+table+` WHERE key = $1::text`, key)
	if len(ids) != 1 {
		t.Fatalf("%s holds %d rows keyed %s after the seed, want 1", table, len(ids), key)
	}
	return ids[0]
}
