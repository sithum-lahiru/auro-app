//go:build acceptance

package gatewayjwt

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, as the seed's other tests do. Every name is qualified,
// and every id is read as text.

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
}

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return s
}

func countRows(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return n
}

// setDatabaseSetting sets a custom setting, such as auro.seed_issuer, on the
// database, so the seed's next connection reads it.
func setDatabaseSetting(t *testing.T, d *dbtest.DB, name, value string) {
	t.Helper()
	db := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{db}.Sanitize()+` SET `+name+` = `+sqlLiteral(value))
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// principalID is the id of the principal keyed key.
func principalID(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	return queryString(t, d, `SELECT id::text FROM registry.principal WHERE key = $1`, key)
}

// resourceID is the id of the resource keyed key.
func resourceID(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	return queryString(t, d, `SELECT id::text FROM registry.resource WHERE key = $1`, key)
}

// identitiesUnder are the identities, under issuer, of the principal keyed key, as
// "subject kind source", sorted.
func identitiesUnder(t *testing.T, d *dbtest.DB, key, issuer string) []string {
	t.Helper()
	const sql = `
		SELECT i.subject || ' ' || i.kind || ' ' || i.source::text
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1 AND i.issuer = $2
		ORDER BY 1`
	rows, err := d.Pool.Query(t.Context(), sql, key, issuer)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return values
}

// decisionRow is what the scenarios read from a decisions.decision row. A null id
// reads as "".
type decisionRow struct {
	seq          int64
	entryPoint   string
	actorID      string
	onBehalfOfID string
	routedToID   string
	result       string
	reasonCode   string
}

// maxSeq is the last seq in decisions.decision, or 0. A row written later has a
// higher one, because seq comes from decisions.decision_seq.
func maxSeq(t *testing.T, d *dbtest.DB) int64 {
	t.Helper()
	var seq int64
	if err := d.Pool.QueryRow(t.Context(), `SELECT coalesce(max(seq), 0) FROM decisions.decision`).Scan(&seq); err != nil {
		t.Fatalf("read decisions.decision's last seq: %v", err)
	}
	return seq
}

// decisionsAfter are the rows of decisions.decision whose seq is above after, in
// order.
func decisionsAfter(t *testing.T, d *dbtest.DB, after int64) []decisionRow {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT seq, entry_point::text, actor_id::text, coalesce(on_behalf_of_id::text, ''),
		       coalesce(routed_to_id::text, ''), result::text, coalesce(reason_code, '')
		FROM decisions.decision
		WHERE seq > $1
		ORDER BY seq`, after)
	if err != nil {
		t.Fatalf("read decisions.decision: %v", err)
	}
	defer rows.Close()
	var out []decisionRow
	for rows.Next() {
		var r decisionRow
		if err := rows.Scan(&r.seq, &r.entryPoint, &r.actorID, &r.onBehalfOfID, &r.routedToID, &r.result, &r.reasonCode); err != nil {
			t.Fatalf("read a decisions.decision row: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read decisions.decision: %v", err)
	}
	return out
}
