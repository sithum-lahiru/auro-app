//go:build acceptance

package personsignin

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, as AURO-71's design says. Every name is qualified, and
// every id is read as text. This change adds no table or column, so every name
// here is one develop already has.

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

// setSeedIssuer makes the Northwind seed put its identities under issuer, as
// AURO-71's design says: ALTER DATABASE before seeding. The tests set neither
// auro.seed_intake_agent_client_id nor auro.seed_applicant_helper_client_id, so
// each agent's subject is its key.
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

func sessionCount(t *testing.T, d *dbtest.DB) int {
	t.Helper()
	return countRows(t, d, `SELECT count(*) FROM auth.session`)
}

// sessionPrincipal is the principal the cookie's auth.session row points at.
func sessionPrincipal(t *testing.T, d *dbtest.DB, cookie string) string {
	t.Helper()
	var id string
	err := d.Pool.QueryRow(t.Context(), `SELECT principal_id::text FROM auth.session WHERE id = $1`,
		sessionID(cookie)).Scan(&id)
	if err != nil {
		t.Fatalf("no auth.session row has the sha256 of the cookie as its id: %v", err)
	}
	return id
}

// principalRow is a registry.principal row, as the scenarios need it. key is
// empty when the column is null.
type principalRow struct{ id, key, kind, status string }

// principalBehind is the principal the identity with issuer and subject belongs
// to, and fails the test when there's no such identity.
func principalBehind(t *testing.T, d *dbtest.DB, issuer, subject string) principalRow {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT p.id::text, coalesce(p.key, ''), p.type::text, p.status::text
		FROM registry.principal_identity i
		JOIN registry.principal p ON p.id = i.principal_id
		WHERE i.issuer = $1 AND i.subject = $2`, issuer, subject)
	if err != nil {
		t.Fatalf("read the principal behind %s: %v", subject, err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (principalRow, error) {
		var p principalRow
		err := row.Scan(&p.id, &p.key, &p.kind, &p.status)
		return p, err
	})
	if err != nil {
		t.Fatalf("read the principal behind %s: %v", subject, err)
	}
	if len(found) != 1 {
		t.Fatalf("%d identities under %s have the subject %s, want 1", len(found), issuer, subject)
	}
	return found[0]
}

// lastSeenAt is the identity's last_seen_at as text, or nil when it's null.
func lastSeenAt(t *testing.T, d *dbtest.DB, issuer, subject string) *string {
	t.Helper()
	var seen *string
	err := d.Pool.QueryRow(t.Context(), `
		SELECT last_seen_at::text FROM registry.principal_identity
		WHERE issuer = $1 AND subject = $2`, issuer, subject).Scan(&seen)
	if err != nil {
		t.Fatalf("read last_seen_at for %s: %v", subject, err)
	}
	return seen
}

// show is a nullable column's value for a failure message.
func show(s *string) string {
	if s == nil {
		return "null"
	}
	return strconv.Quote(*s)
}

// seededPerson reads a seeded person by registry.principal.key, such as
// maya.chen, with their oidc identity under issuer.
func seededPerson(t *testing.T, d *dbtest.DB, issuer, key string) (principalID, subject string) {
	t.Helper()
	err := d.Pool.QueryRow(t.Context(), `
		SELECT p.id::text, i.subject
		FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1 AND i.issuer = $2 AND i.kind = 'oidc'`, key, issuer).Scan(&principalID, &subject)
	if err != nil {
		t.Fatalf("the seed has no %s with an oidc identity under %s: %v", key, issuer, err)
	}
	return principalID, subject
}

func retire(t *testing.T, d *dbtest.DB, principalID string) {
	t.Helper()
	mustExec(t, d, `
		UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now()
		WHERE id = $1`, principalID)
}

// newGroup commits a declared group, mapped from claimValue under issuer, and
// returns its id.
func newGroup(t *testing.T, d *dbtest.DB, issuer, claimValue string) string {
	t.Helper()
	id := newUUID()
	mustExec(t, d, `
		INSERT INTO registry."group" (id, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'declared', 'active', now(), now())`,
		id, "group:northwind-"+id, "Northwind "+claimValue)
	mustExec(t, d, `INSERT INTO registry.group_mapping (group_id, issuer, claim_value) VALUES ($1, $2, $3)`,
		id, issuer, claimValue)
	return id
}

// memberships are a principal's registry.group_member rows as
// "group source issuer", sorted.
func memberships(t *testing.T, d *dbtest.DB, principalID string) []string {
	t.Helper()
	rows := allStrings(t, d, `
		SELECT group_id::text || ' ' || source::text || ' ' || coalesce(issuer, '')
		FROM registry.group_member WHERE principal_id = $1`, principalID)
	slices.Sort(rows)
	return rows
}

// addApp commits the "an app" scenario's fixture: an active, declared app
// principal, with an oidc identity under issuer whose subject is the app's key.
// No seeded app has an identity, so the test makes one, as design.md's test
// strategy says. It returns the subject.
func addApp(t *testing.T, d *dbtest.DB, issuer string) string {
	t.Helper()
	principalID := newUUID()
	key := "northwind-records-sync-" + randomHex(4)
	mustExec(t, d, `
		INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, 'app', $2, 'Northwind records sync', 'declared', 'active', now(), now())`,
		principalID, key)
	mustExec(t, d, `
		INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
		VALUES ($1, $2, $3, $4, 'oidc', 'declared', now())`,
		newUUID(), principalID, issuer, key)
	return key
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
