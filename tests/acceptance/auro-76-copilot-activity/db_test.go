//go:build acceptance

package copilotactivity

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, as AURO-71's design says. Every name is qualified, and
// every id is read as text.

// seedIssuer is auro.seed_issuer for databases no registry serves. It is
// fictional.
const seedIssuer = "https://auth.northwind.test/realms/auro"

var eightSchemas = []string{"vocab", "registry", "decisions", "approvals", "connect", "jobs", "auth", "evidence"}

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

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return s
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

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// setDatabaseSettings sets each auro.seed_* setting on the database, as
// design.md says locked tests do: ALTER DATABASE before seeding.
func setDatabaseSettings(t *testing.T, d *dbtest.DB, settings map[string]string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET `+key+` = `+sqlLiteral(settings[key]))
	}
}

// unseededDB is a migrated database with auro.seed_issuer and seed's settings
// in place, and nothing seeded yet.
func unseededDB(t *testing.T, issuer string, seed map[string]string) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	settings := map[string]string{"auro.seed_issuer": issuer}
	maps.Copy(settings, seed)
	setDatabaseSettings(t, d, settings)
	return d
}

// newSeededDB is unseededDB, seeded. It fails the test if the seed fails.
func newSeededDB(t *testing.T, issuer string, seed map[string]string) *dbtest.DB {
	t.Helper()
	d := unseededDB(t, issuer, seed)
	d.Seed(t)
	return d
}

// seedRecorder stands in for the test while a seed that has to fail runs. It
// records a failure rather than failing the test. Fatal, Fatalf and FailNow end
// the goroutine, as testing.T's do.
type seedRecorder struct {
	testing.TB
	mu     sync.Mutex
	failed bool
	notes  []string
}

func (r *seedRecorder) note(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed = true
	r.notes = append(r.notes, msg)
}

func (r *seedRecorder) Error(args ...any)                 { r.note(fmt.Sprint(args...)) }
func (r *seedRecorder) Errorf(format string, args ...any) { r.note(fmt.Sprintf(format, args...)) }
func (r *seedRecorder) Fail()                             { r.note("Fail") }
func (r *seedRecorder) FailNow()                          { r.note("FailNow"); runtime.Goexit() }
func (r *seedRecorder) Fatal(args ...any)                 { r.note(fmt.Sprint(args...)); runtime.Goexit() }

func (r *seedRecorder) Fatalf(format string, args ...any) {
	r.note(fmt.Sprintf(format, args...))
	runtime.Goexit()
}

func (r *seedRecorder) Failed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed
}

// seedOutcome runs d.Seed, the same way every other test seeds, and reports
// whether it failed and what it said, without failing t.
func seedOutcome(t *testing.T, d *dbtest.DB) (bool, string) {
	t.Helper()
	rec := &seedRecorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.Seed(rec)
	}()
	<-done
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return rec.failed, strings.Join(rec.notes, "\n")
}

// interactionRow is one connect.interaction row. Empty strings are nulls.
type interactionRow struct {
	id            string
	status        string
	matchMethod   string
	personID      string
	provisionalID string // provisional_decision_id
	confirmedID   string // confirmed_decision_id
	confirmedAt   bool   // confirmed_at is set
	items         string // the items array, as JSON
}

// interaction is the row for Microsoft's account, thread and message, and false
// when there is none.
func (e *env) interaction(t *testing.T, account, thread, message string) (interactionRow, bool) {
	t.Helper()
	var row interactionRow
	var match, personID, provisional, confirmed *string
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT id::text, status, match_method, person_id::text, provisional_decision_id::text,
		       confirmed_decision_id::text, confirmed_at IS NOT NULL, items::text
		FROM connect.interaction
		WHERE vendor = $1 AND account_ref = $2 AND thread_ref = $3 AND message_ref = $4`,
		vendor, account, thread, message).Scan(
		&row.id, &row.status, &match, &personID, &provisional, &confirmed, &row.confirmedAt, &row.items)
	if errors.Is(err, pgx.ErrNoRows) {
		return interactionRow{}, false
	}
	if err != nil {
		t.Fatalf("read the interaction %s, %s: %v", thread, message, err)
	}
	row.matchMethod, row.personID = deref(match), deref(personID)
	row.provisionalID, row.confirmedID = deref(provisional), deref(confirmed)
	return row, true
}

func (e *env) mustInteraction(t *testing.T, account, thread, message string) interactionRow {
	t.Helper()
	row, ok := e.interaction(t, account, thread, message)
	if !ok {
		t.Fatalf("connect.interaction has no row for %s, %s and %s", account, thread, message)
	}
	return row
}

// interactionJSON is the whole row as JSON text, for scenarios that end "the row
// is unchanged".
func (e *env) interactionJSON(t *testing.T, id string) string {
	t.Helper()
	return queryString(t, e.db, `SELECT to_jsonb(r)::text FROM connect.interaction r WHERE r.id = $1`, id)
}

func (e *env) interactionCount(t *testing.T) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM connect.interaction`)
}

func (e *env) keyCount(t *testing.T, account, thread, message string) int {
	t.Helper()
	return countRows(t, e.db, `
		SELECT count(*) FROM connect.interaction
		WHERE vendor = $1 AND account_ref = $2 AND thread_ref = $3 AND message_ref = $4`,
		vendor, account, thread, message)
}

func (e *env) identityCount(t *testing.T, issuer, subject string) int {
	t.Helper()
	return countRows(t, e.db, `
		SELECT count(*) FROM registry.principal_identity WHERE issuer = $1 AND subject = $2`, issuer, subject)
}

func (e *env) personCount(t *testing.T) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM registry.principal WHERE type = 'person'`)
}

// observedPerson commits an observed person and identity for who, as the
// Authorizer inserts an unknown actor (AURO-89), and returns the principal's id.
func (e *env) observedPerson(t *testing.T, who *actor) string {
	t.Helper()
	id := newUUID()
	mustExec(t, e.db, `
		INSERT INTO registry.principal (id, type, source, status, first_seen_at, created_at, updated_at)
		VALUES ($1, 'person', 'observed', 'active', now(), now(), now())`, id)
	mustExec(t, e.db, `
		INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
		VALUES ($1, $2, $3, $4, 'oidc', 'observed', now())`, newUUID(), id, who.Issuer, who.Subject)
	return id
}

// itemsHold reports whether an item in a connect.interaction items array has key
// set to value.
func itemsHold(t *testing.T, items, key, value string) bool {
	t.Helper()
	var list []map[string]any
	if err := json.Unmarshal([]byte(items), &list); err != nil {
		t.Fatalf("connect.interaction.items is not an array of objects: %v\n%s", err, items)
	}
	for _, it := range list {
		if got, ok := it[key].(string); ok && got == value {
			return true
		}
	}
	return false
}

func (e *env) sourceCount(t *testing.T, kind, account string) int {
	t.Helper()
	return countRows(t, e.db, `
		SELECT count(*) FROM connect.source WHERE vendor = $1 AND kind = $2 AND account_ref = $3`,
		vendor, kind, account)
}

// sourceCursor is connect.source.cursor, and "" when it is null.
func (e *env) sourceCursor(t *testing.T, kind, account string) string {
	t.Helper()
	var cursor *string
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT cursor FROM connect.source WHERE vendor = $1 AND kind = $2 AND account_ref = $3`,
		vendor, kind, account).Scan(&cursor)
	if err != nil {
		t.Fatalf("read the cursor of the %s source for %s: %v", kind, account, err)
	}
	return deref(cursor)
}

// runStatuses is the status of every connect.sync_run of a source, oldest first.
func (e *env) runStatuses(t *testing.T, kind, account string) []string {
	t.Helper()
	return allStrings(t, e.db, `
		SELECT r.status
		FROM connect.sync_run r
		JOIN connect.source s ON s.id = r.source_id
		WHERE s.vendor = $1 AND s.kind = $2 AND s.account_ref = $3
		ORDER BY r.started_at`, vendor, kind, account)
}

// syncRun is one connect.sync_run row: its status, its error or "", and whether
// finished_at is set.
type syncRun struct {
	status   string
	errText  string
	finished bool
}

func (e *env) syncRun(t *testing.T, id string) syncRun {
	t.Helper()
	var r syncRun
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT status, coalesce(error, ''), finished_at IS NOT NULL FROM connect.sync_run WHERE id = $1`,
		id).Scan(&r.status, &r.errText, &r.finished)
	if err != nil {
		t.Fatalf("read connect.sync_run %s: %v", id, err)
	}
	return r
}

func (e *env) labelCount(t *testing.T, account, externalID string) int {
	t.Helper()
	return countRows(t, e.db, `
		SELECT count(*) FROM registry.label WHERE vendor = $1 AND account_ref = $2 AND external_id = $3`,
		vendor, account, externalID)
}

// labelRetired reports whether the label's retired_at is set, failing the test
// when there is no such label.
func (e *env) labelRetired(t *testing.T, account, externalID string) bool {
	t.Helper()
	var retired bool
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT retired_at IS NOT NULL FROM registry.label
		WHERE vendor = $1 AND account_ref = $2 AND external_id = $3`,
		vendor, account, externalID).Scan(&retired)
	if err != nil {
		t.Fatalf("read registry.label %s for %s: %v", externalID, account, err)
	}
	return retired
}

// databaseText is every row of every table in the eight schemas as JSON text, so
// a test can look for a value anywhere in the database.
func databaseText(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	tables := allStrings(t, d, `
		SELECT format('%I.%I', schemaname, tablename) FROM pg_catalog.pg_tables
		WHERE schemaname::text = ANY($1) ORDER BY 1`, eightSchemas)
	if len(tables) == 0 {
		t.Fatal("found no tables in the eight schemas")
	}
	var all strings.Builder
	for _, table := range tables {
		for _, row := range allStrings(t, d, `SELECT to_jsonb(r)::text FROM `+table+` r`) {
			all.WriteString(row)
			all.WriteByte('\n')
		}
	}
	return all.String()
}
