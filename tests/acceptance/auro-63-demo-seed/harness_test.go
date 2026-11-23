//go:build acceptance

// Package demoseed holds the locked acceptance tests of AURO-63, written from
// the plan before any seed change exists (ADR-007, ADR-008). They reach the
// seed the way AURO-67's and AURO-76's seed tests do:
//
//  1. dbtest.New for an empty migrated database, then, where a scenario fixes
//     the date, ALTER DATABASE sets auro.seed_now before Seed runs, as
//     design.md's data change 0 says tests do;
//  2. Seed, which loads demo/northwind/seed.sql as auro_migrate;
//  3. plain SQL through dbtest's Pool, the container's superuser, to read what
//     the seed wrote, and AsRole for a statement a role runs;
//  4. for Northwind's case file, `authorizer -cases`, as AURO-19's tests run it.
//
// Tables and columns are AURO-67's contract.sql. Every name is qualified, every
// id is read as text, and every value is fictional Northwind data.
//
// Each Test is one requirement of specs/demo-environment/spec.md, and each
// subtest is one of its scenarios, by name. A subtest whose name starts "not a
// scenario" checks the requirement's own sentence.
package demoseed

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const (
	roleMigrate  = "auro_migrate"
	roleRegistry = "auro_registry"

	// codeRestrictViolation is what the decision log's append-only trigger raises.
	codeRestrictViolation = "23001"
)

// The two values of auro.seed_now the spec's scenarios fix.
var (
	demoDay = time.Date(2026, 12, 1, 0, 30, 0, 0, time.UTC)
	juneDay = time.Date(2027, 6, 3, 9, 0, 0, 0, time.UTC)
)

// seeded is one migrated database loaded with the Northwind seed, and the
// seed's clock.
type seeded struct {
	name  string // for messages
	db    *dbtest.DB
	clock time.Time
}

// seedAt seeds a new database with auro.seed_now set to clock. Seed opens a new
// connection, so it reads the database's setting.
func seedAt(t *testing.T, clock time.Time) seeded {
	t.Helper()
	d := dbtest.New(t)
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+
		` SET auro.seed_now = `+sqlLiteral(clock.UTC().Format(time.RFC3339)))
	d.Seed(t)
	return seeded{name: "auro.seed_now " + clock.UTC().Format(time.RFC3339), db: d, clock: clock.UTC()}
}

// seedToday seeds a new database with auro.seed_now unset, so the seed's clock
// is now(). Its clock is the database's now() once the seed has finished, which
// is no earlier than the seed's own.
func seedToday(t *testing.T) seeded {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	return seeded{name: "auro.seed_now unset", db: d, clock: queryTime(t, d, `SELECT now()`)}
}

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

func queryTime(t *testing.T, d *dbtest.DB, sql string, args ...any) time.Time {
	t.Helper()
	var at time.Time
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&at); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return at.UTC()
}

func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	got, err := selectStrings(t.Context(), d.Pool, sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return got
}

// querier is what a pool and a transaction share, so a read can run inside an
// AsRole and see that transaction's work.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func selectStrings(ctx context.Context, q querier, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// statement runs one statement as role in its own AsRole, which rolls back, and
// returns the statement's error.
func statement(t *testing.T, d *dbtest.DB, role, sql string, args ...any) error {
	t.Helper()
	ctx := t.Context()
	return d.AsRole(t, role, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("want SQLSTATE %s, got %v", code, err)
	}
	if pgErr.Code != code {
		t.Fatalf("want SQLSTATE %s, got %s: %s", code, pgErr.Code, pgErr.Message)
	}
}

// rowJSON is a whole decision as text, for "the row is unchanged".
func rowJSON(t *testing.T, d *dbtest.DB, id string) string {
	t.Helper()
	return queryString(t, d, `SELECT to_jsonb(r)::text FROM decisions.decision r WHERE r.id = $1`, id)
}

// partitions are the names of decisions.decision's partitions.
func partitions(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	return allStrings(t, d, `
		SELECT c.relname::text
		FROM pg_catalog.pg_inherits i
		JOIN pg_catalog.pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'decisions.decision'::regclass
		ORDER BY 1`)
}

// oldestAndNewest are min(at) and max(at) of the log. It fails the test on an
// empty log, so no scenario can pass on no rows.
func oldestAndNewest(t *testing.T, s seeded) (time.Time, time.Time) {
	t.Helper()
	if countRows(t, s.db, `SELECT count(*) FROM decisions.decision`) == 0 {
		t.Fatalf("with %s, the seed wrote no decisions", s.name)
	}
	return queryTime(t, s.db, `SELECT min("at") FROM decisions.decision`),
		queryTime(t, s.db, `SELECT max("at") FROM decisions.decision`)
}

// wantOnItsClock fails the test unless the newest seeded decision is in the day
// before the seed's clock. The scene rows are 2 hours to 15 minutes old and stay
// the newest (design.md, data change 2), so a seed that ignored auro.seed_now
// shows here rather than passing a dated scenario on today's rows.
func wantOnItsClock(t *testing.T, s seeded) {
	t.Helper()
	_, newest := oldestAndNewest(t, s)
	if newest.After(s.clock) || !newest.After(s.clock.Add(-24*time.Hour)) {
		t.Fatalf("with %s, the newest seeded decision is at %s, want it in the day before %s: the seed didn't run on its clock",
			s.name, newest.Format(time.RFC3339), s.clock.Format(time.RFC3339))
	}
}

func wantDefaultEmpty(t *testing.T, s seeded) {
	t.Helper()
	if n := countRows(t, s.db, `SELECT count(*) FROM decisions.decision_default`); n != 0 {
		t.Errorf("with %s, decisions.decision_default holds %d rows, want it empty", s.name, n)
	}
}

// root is the repository's root: go test runs a package's tests in its directory.
func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}

func day(at time.Time) string {
	return at.UTC().Format(time.DateOnly)
}

func show(at time.Time) string {
	return at.UTC().Format(time.RFC3339)
}
