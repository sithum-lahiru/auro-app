//go:build acceptance

package signout

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, as AURO-71's design says. Every name is qualified, and
// every id is read as text. The two columns this change adds are
// auth.session.id_token and auth.session.logout_hint, both nullable text, as
// design.md's migration makes them.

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

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// setSeedIssuer makes the Northwind seed put its people under issuer, as
// AURO-71's design says: ALTER DATABASE before seeding.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = `+sqlLiteral(issuer))
}

// sessionID is auth.session.id for a session cookie: the sha256 of its ASCII
// value.
func sessionID(cookie string) []byte {
	sum := sha256.Sum256([]byte(cookie))
	return sum[:]
}

func sessionExists(t *testing.T, d *dbtest.DB, cookie string) bool {
	t.Helper()
	return countRows(t, d, `SELECT count(*) FROM auth.session WHERE id = $1`, sessionID(cookie)) == 1
}

// sessionOwner is the principal and identity a session row points at.
func sessionOwner(t *testing.T, d *dbtest.DB, cookie string) (principalID, identityID string) {
	t.Helper()
	err := d.Pool.QueryRow(t.Context(), `
		SELECT principal_id::text, identity_id::text FROM auth.session WHERE id = $1`,
		sessionID(cookie)).Scan(&principalID, &identityID)
	if err != nil {
		t.Fatalf("no auth.session row has the sha256 of the cookie as its id: %v", err)
	}
	return principalID, identityID
}

// hints are what a session row holds for sign-out. A nil is a null column.
type hints struct {
	idToken    *string
	logoutHint *string
}

// storedHints reads auth.session.id_token and auth.session.logout_hint for the
// cookie's row.
func storedHints(t *testing.T, d *dbtest.DB, cookie string) hints {
	t.Helper()
	var h hints
	err := d.Pool.QueryRow(t.Context(), `
		SELECT id_token, logout_hint FROM auth.session WHERE id = $1`,
		sessionID(cookie)).Scan(&h.idToken, &h.logoutHint)
	if err != nil {
		t.Fatalf("read id_token and logout_hint from the cookie's auth.session row: %v", err)
	}
	return h
}

// show is a nullable column's value for a failure message.
func show(s *string) string {
	if s == nil {
		return "null"
	}
	return strconv.Quote(*s)
}

// principalOf is the principal behind an issuer and subject.
func principalOf(t *testing.T, d *dbtest.DB, issuer, subject string) string {
	t.Helper()
	return queryString(t, d, `
		SELECT principal_id::text FROM registry.principal_identity
		WHERE issuer = $1 AND subject = $2`, issuer, subject)
}

func retire(t *testing.T, d *dbtest.DB, principalID string) {
	t.Helper()
	mustExec(t, d, `
		UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now()
		WHERE id = $1`, principalID)
}

// databaseText is every row of every table outside Postgres's own schemas, as
// JSON text, so a test can look for a value anywhere in the database. bytea
// shows as hex. Each column named in except, as "schema.table.column", is left
// out of its table's rows.
func databaseText(t *testing.T, d *dbtest.DB, except ...string) string {
	t.Helper()
	type table struct{ schema, name string }
	rows, err := d.Pool.Query(t.Context(), `
		SELECT schemaname::text, tablename::text FROM pg_catalog.pg_tables
		WHERE schemaname::text <> 'information_schema' AND left(schemaname::text, 3) <> 'pg_'
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatalf("list the tables: %v", err)
	}
	tables, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (table, error) {
		var tb table
		err := row.Scan(&tb.schema, &tb.name)
		return tb, err
	})
	if err != nil {
		t.Fatalf("list the tables: %v", err)
	}
	if len(tables) == 0 {
		t.Fatal("found no tables outside Postgres's own schemas")
	}
	var all strings.Builder
	for _, tb := range tables {
		row := "to_jsonb(r)"
		for _, column := range except {
			if owner, name, ok := cutLast(column, "."); ok && owner == tb.schema+"."+tb.name {
				row += " - " + sqlLiteral(name)
			}
		}
		from := pgx.Identifier{tb.schema, tb.name}.Sanitize()
		for _, text := range allStrings(t, d, `SELECT (`+row+`)::text FROM `+from+` r`) {
			all.WriteString(text)
			all.WriteByte('\n')
		}
	}
	return all.String()
}

func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// cookieForms are the ways a session cookie could sit in a column.
func cookieForms(cookie string) map[string]string {
	forms := map[string]string{
		"the session cookie":        cookie,
		"the session cookie as hex": hex.EncodeToString([]byte(cookie)),
	}
	if raw, err := b64.DecodeString(cookie); err == nil {
		forms["the session cookie's bytes as hex"] = hex.EncodeToString(raw)
	}
	return forms
}

// idTokenForms are the ways an ID token could sit in a column: whole, or by the
// signature only it carries.
func idTokenForms(token string) map[string]string {
	return map[string]string{
		"the ID token":             token,
		"the ID token's signature": token[strings.LastIndex(token, ".")+1:],
	}
}
