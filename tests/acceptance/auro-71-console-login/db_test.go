//go:build acceptance

package consolelogin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, as design.md says. Every name is qualified, and every id
// is read as text.

var eightSchemas = []string{"vocab", "registry", "decisions", "approvals", "connect", "jobs", "auth", "evidence"}

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

// execLater runs sql without the test's context, which has ended by the time a
// cleanup runs.
func execLater(d *dbtest.DB, sql string) {
	_, _ = d.Pool.Exec(context.Background(), sql)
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

// setSeedIssuer makes the Northwind seed put its people under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = `+sqlLiteral(issuer))
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// sessionID is auth.session.id for a session cookie: the sha256 of its ASCII value.
func sessionID(cookie string) []byte {
	sum := sha256.Sum256([]byte(cookie))
	return sum[:]
}

func sessionExists(t *testing.T, d *dbtest.DB, cookie string) bool {
	t.Helper()
	return countRows(t, d, `SELECT count(*) FROM auth.session WHERE id = $1`, sessionID(cookie)) == 1
}

func sessionCount(t *testing.T, d *dbtest.DB) int {
	t.Helper()
	return countRows(t, d, `SELECT count(*) FROM auth.session`)
}

type sessionRow struct {
	principalID string
	identityID  string
	roles       []string
}

func readSession(t *testing.T, d *dbtest.DB, cookie string) sessionRow {
	t.Helper()
	var row sessionRow
	err := d.Pool.QueryRow(t.Context(), `
		SELECT principal_id::text, identity_id::text, roles
		FROM auth.session WHERE id = $1`, sessionID(cookie)).Scan(&row.principalID, &row.identityID, &row.roles)
	if err != nil {
		t.Fatalf("no auth.session row has the sha256 of the cookie as its id: %v", err)
	}
	return row
}

// principalOf is the principal behind an issuer and subject.
func principalOf(t *testing.T, d *dbtest.DB, issuer, subject string) string {
	t.Helper()
	return queryString(t, d, `
		SELECT principal_id::text FROM registry.principal_identity
		WHERE issuer = $1 AND subject = $2`, issuer, subject)
}

func identityCount(t *testing.T, d *dbtest.DB, issuer, subject string) int {
	t.Helper()
	return countRows(t, d, `
		SELECT count(*) FROM registry.principal_identity
		WHERE issuer = $1 AND subject = $2`, issuer, subject)
}

// seededPerson reads a seeded person by registry.principal.key, such as maya.chen,
// with their oidc identity under issuer.
func seededPerson(t *testing.T, d *dbtest.DB, issuer, key string) (principalID, identityID, subject string) {
	t.Helper()
	err := d.Pool.QueryRow(t.Context(), `
		SELECT p.id::text, i.id::text, i.subject
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1 AND i.issuer = $2 AND i.kind = 'oidc'`, key, issuer).Scan(&principalID, &identityID, &subject)
	if err != nil {
		t.Fatalf("the seed has no %s with an oidc identity under %s: %v", key, issuer, err)
	}
	return principalID, identityID, subject
}

// displayName is the principal's display_name, and false when it is null.
func displayName(t *testing.T, d *dbtest.DB, issuer, subject string) (string, bool) {
	t.Helper()
	var name *string
	err := d.Pool.QueryRow(t.Context(), `
		SELECT p.display_name
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE i.issuer = $1 AND i.subject = $2`, issuer, subject).Scan(&name)
	if err != nil {
		t.Fatalf("read the display name for %s: %v", subject, err)
	}
	if name == nil {
		return "", false
	}
	return *name, true
}

func retire(t *testing.T, d *dbtest.DB, principalID string) {
	t.Helper()
	mustExec(t, d, `
		UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now()
		WHERE id = $1`, principalID)
}

// memberships are a principal's group_member rows as "group source issuer", sorted.
// withSeen adds seen_at.
func memberships(t *testing.T, d *dbtest.DB, principalID string, withSeen bool) []string {
	t.Helper()
	sql := `SELECT group_id::text || ' ' || source::text || ' ' || issuer FROM registry.group_member WHERE principal_id = $1`
	if withSeen {
		sql = `SELECT group_id::text || ' ' || source::text || ' ' || issuer || ' ' || seen_at::text FROM registry.group_member WHERE principal_id = $1`
	}
	rows := allStrings(t, d, sql, principalID)
	slices.Sort(rows)
	return rows
}

// newGroup commits a declared group, mapped from each claim value under issuer.
func newGroup(t *testing.T, d *dbtest.DB, issuer string, claimValues ...string) string {
	t.Helper()
	id := newUUID()
	mustExec(t, d, `
		INSERT INTO registry."group" (id, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'declared', 'active', now(), now())`,
		id, "group:northwind-"+id, "Northwind "+claimValues[0])
	for _, value := range claimValues {
		mustExec(t, d, `INSERT INTO registry.group_mapping (group_id, issuer, claim_value) VALUES ($1, $2, $3)`,
			id, issuer, value)
	}
	return id
}

// databaseText is every row of every table in the eight schemas as JSON text, so a
// test can look for a value anywhere in the database. bytea shows as hex.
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

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
