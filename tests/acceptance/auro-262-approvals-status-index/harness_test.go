//go:build acceptance

// Package approvalsstatusindex holds the locked acceptance tests of AURO-262's
// data-model delta, written from the plan before any code exists (ADR-007,
// ADR-008). The change is one migration, so what they test is the schema, and
// the plans Postgres makes with it:
//
//   - The catalogue, pg_index and pg_indexes, on dbtest databases, as AURO-67's
//     and AURO-193's locked tests read it.
//   - The migrations, run down and up through internal/db, as AURO-238's locked
//     "rows from before" runs them.
//   - EXPLAIN (FORMAT JSON) of the queries the plan names, as they stand in
//     internal/approvals/queries.sql. The plan changes no query's text
//     (proposal.md, What changes), so the tests read each query from that file
//     by its sqlc name and bind its parameters by name. A copy kept here could
//     drift from what the registry and the Authorizer run.
//
// They use only names already on develop: internal/db, its dbtest, and
// approvals.TokenHash. So they compile before the change, and fail until its
// migration is there. Every row they add is Northwind's: the seed's intake
// agent, Jordan Blake, finance-leads and the case system's update tool.
//
// Each Test is one requirement of specs/data-model/spec.md, and each subtest
// one of its scenarios, by name.
package approvalsstatusindex

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// seedIssuer is the fictional issuer the seed puts its people under, as AURO-28's
// locked tests set it.
const seedIssuer = "https://id.northwind.test/realms/auro"

// The index this change adds, and the primary key of approvals.approval.
const (
	pendingIndex = "approval_pending_requested"
	primaryKey   = "approval_pkey"
)

// The registry keys the scenarios name. Every one is the seed's.
const (
	keyIntakeAgent  = "intake-agent"
	keyJordan       = "jordan.blake"
	keyUpdateCase   = "case-system.update-case"
	keyUpdatesGate  = "case-updates-need-approval"
	keyFinanceLeads = "finance-leads"
)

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

// seededDB is a migrated database with the Northwind seed, its people under
// seedIssuer.
func seededDB(t *testing.T) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	setSeedIssuer(t, d, seedIssuer)
	d.Seed(t)
	return d
}

// indexExists reports whether the schema approvals holds an index named
// approval_pending_requested, on any table.
func indexExists(t *testing.T, d *dbtest.DB) bool {
	t.Helper()
	var found bool
	err := d.Pool.QueryRow(t.Context(), `
		SELECT EXISTS (
		  SELECT FROM pg_catalog.pg_indexes
		  WHERE schemaname = 'approvals' AND indexname = $1::text)`,
		pendingIndex).Scan(&found)
	if err != nil {
		t.Fatalf("read the indexes of the schema approvals: %v", err)
	}
	return found
}

// indexDef is approval_pending_requested's definition as pg_indexes prints it,
// when approvals.approval has it.
func indexDef(t *testing.T, d *dbtest.DB) (string, bool) {
	t.Helper()
	var def string
	err := d.Pool.QueryRow(t.Context(), `
		SELECT indexdef FROM pg_catalog.pg_indexes
		WHERE schemaname = 'approvals' AND tablename = 'approval' AND indexname = $1::text`,
		pendingIndex).Scan(&def)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}
	if err != nil {
		t.Fatalf("read the indexes of approvals.approval: %v", err)
	}
	return def, true
}

// repoRoot is the repository's root: go test runs a package's tests in its
// directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return dir
}
