//go:build acceptance

package approvalsservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser. Every name is qualified, because a role keeps the
// session's search_path, and every id is read as text. The tables and columns
// are AURO-67's contract.sql.

const (
	roleMigrate    = "auro_migrate"
	roleRegistry   = "auro_registry"
	roleAuthorizer = "auro_authorizer"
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

// queryID is a query's one id, read as text.
func queryID(t *testing.T, d *dbtest.DB, sql string, args ...any) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(queryString(t, d, sql, args...))
	if err != nil {
		t.Fatalf("not an id: %v\n%s %v", err, sql, args)
	}
	return id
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

func countRows(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return n
}

// rowJSON is a whole row as text, for scenarios that end "unchanged".
func rowJSON(t *testing.T, d *dbtest.DB, table, id string) string {
	t.Helper()
	return queryString(t, d, "SELECT to_jsonb(r)::text FROM "+table+" r WHERE r.id = $1", id)
}

func wantRowUnchanged(t *testing.T, d *dbtest.DB, table, id, before string) {
	t.Helper()
	if got := rowJSON(t, d, table, id); got != before {
		t.Errorf("%s %s changed:\nbefore %s\n after %s", table, id, before, got)
	}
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

// approvalRow is what the scenarios read back from approvals.approval.
type approvalRow struct {
	status    string
	decidedAt *time.Time
	decidedBy *string
	note      *string
	updatedAt time.Time
}

func (e *env) approval(t *testing.T, id uuid.UUID) approvalRow {
	t.Helper()
	var r approvalRow
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT status, decided_at, decided_by_id::text, note, updated_at
		FROM approvals.approval WHERE id = $1`, id.String()).Scan(&r.status, &r.decidedAt, &r.decidedBy, &r.note, &r.updatedAt)
	if err != nil {
		t.Fatalf("read approval %s: %v", id, err)
	}
	return r
}

func (e *env) wantStatusOf(t *testing.T, id uuid.UUID, want string) {
	t.Helper()
	if got := e.approval(t, id).status; got != want {
		t.Errorf("approval %s is %s, want %s", id, got, want)
	}
}

// tokens is how many approvals.token rows hold the approval's id.
func (e *env) tokens(t *testing.T, approval uuid.UUID) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM approvals.token WHERE approval_id = $1`, approval.String())
}

// approvers is the approval's pool, as principal ids, sorted.
func (e *env) approvers(t *testing.T, approval uuid.UUID) []string {
	t.Helper()
	return sorted(allStrings(t, e.db, `
		SELECT principal_id::text FROM approvals.approver WHERE approval_id = $1`, approval.String()))
}

// activePeople are the keys of the active people in a group, sorted.
func (e *env) activePeople(t *testing.T, group string) []string {
	t.Helper()
	return sorted(allStrings(t, e.db, `
		SELECT DISTINCT coalesce(p.key, p.id::text)
		FROM registry.group_member m
		JOIN registry."group" g ON g.id = m.group_id
		JOIN registry.principal p ON p.id = m.principal_id
		WHERE g.key = $1 AND p.type = 'person' AND p.status = 'active'`, group))
}

// joinGroup adds a declared membership of person in group until the test ends.
func (e *env) joinGroup(t *testing.T, person, group string) {
	t.Helper()
	mustExec(t, e.db, `
		INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
		SELECT g.id, p.id, 'declared'::vocab.object_source, ''::text, now()
		FROM registry."group" g, registry.principal p
		WHERE g.key = $1 AND p.key = $2`, group, person)
	t.Cleanup(func() {
		_, _ = e.db.Pool.Exec(context.Background(), `
			DELETE FROM registry.group_member m
			USING registry."group" g, registry.principal p
			WHERE m.group_id = g.id AND m.principal_id = p.id
			  AND g.key = $1 AND p.key = $2 AND m.source = 'declared'`, group, person)
	})
}

// retire retires a principal until the test ends.
func (e *env) retire(t *testing.T, principal uuid.UUID) {
	t.Helper()
	mustExec(t, e.db, `
		UPDATE registry.principal SET status = 'retired', retired_at = now(), updated_at = now()
		WHERE id = $1`, principal.String())
	t.Cleanup(func() {
		_, _ = e.db.Pool.Exec(context.Background(), `
			UPDATE registry.principal SET status = 'active', retired_at = NULL, updated_at = now()
			WHERE id = $1`, principal.String())
	})
}

// addNotification is a sent teams notification of an approval to one approver,
// as the notifier records a card. It returns the notification's id.
func (e *env) addNotification(t *testing.T, approval, approver uuid.UUID) uuid.UUID {
	t.Helper()
	id := newID()
	mustExec(t, e.db, `
		INSERT INTO approvals.notification (id, approval_id, approver_id, channel, refs, sent_at, created_at)
		VALUES ($1, $2, $3, 'teams', '{}', $4, $4)`,
		id.String(), approval.String(), approver.String(), e.clock.Now())
	return id
}

// notificationRow is one approvals.notification row of an approval.
type notificationRow struct {
	id, approver, channel string
}

func (e *env) notificationsOf(t *testing.T, approval uuid.UUID) []notificationRow {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), `
		SELECT id::text, approver_id::text, channel FROM approvals.notification WHERE approval_id = $1`,
		approval.String())
	if err != nil {
		t.Fatalf("read the approval's notifications: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (notificationRow, error) {
		var n notificationRow
		err := row.Scan(&n.id, &n.approver, &n.channel)
		return n, err
	})
	if err != nil {
		t.Fatalf("read the approval's notifications: %v", err)
	}
	return out
}

// onlyNotification is the approval's one notification row, failing the test
// unless there is exactly one.
func (e *env) onlyNotification(t *testing.T, approval uuid.UUID) uuid.UUID {
	t.Helper()
	rows := e.notificationsOf(t, approval)
	if len(rows) != 1 {
		t.Fatalf("%d approvals.notification rows for the approval, want exactly 1: %v", len(rows), rows)
	}
	id, err := uuid.Parse(rows[0].id)
	if err != nil {
		t.Fatalf("a notification id that isn't a UUID: %v", err)
	}
	return id
}

// The role helpers, as AURO-67's locked tests have them.

// querier is what a pool and a transaction share.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// wantCount returns an error unless the count query gives want. It returns
// rather than fails, so it can run inside an AsRole.
func wantCount(ctx context.Context, q querier, want int, sql string, args ...any) error {
	var got int
	if err := q.QueryRow(ctx, sql, args...).Scan(&got); err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("want count %d, got %d: %s", want, got, sql)
	}
	return nil
}

// execOne returns an error unless the statement touched exactly one row.
func execOne(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("want one row affected, got %d: %s", tag.RowsAffected(), sql)
	}
	return nil
}

// mustAsRole runs fn through dbtest's AsRole, which always rolls back, and fails
// the test if fn returns an error.
func mustAsRole(t *testing.T, d *dbtest.DB, role string, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := d.AsRole(t, role, fn); err != nil {
		t.Fatalf("as %s: %v", role, err)
	}
}

// commitAsRole runs fn as role and keeps its work, for a later statement to see.
func commitAsRole(t *testing.T, d *dbtest.DB, role string, fn func(tx pgx.Tx) error) {
	t.Helper()
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
			return err
		}
		return fn(tx)
	})
	if err != nil {
		t.Fatalf("as %s, committed: %v", role, err)
	}
}

// statement runs one statement in its own AsRole, because a refused statement
// aborts its transaction, and returns the statement's error.
func statement(t *testing.T, d *dbtest.DB, role, sql string, args ...any) error {
	t.Helper()
	ctx := t.Context()
	return d.AsRole(t, role, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

// deniedAs runs one statement as role and wants permission denied.
func deniedAs(t *testing.T, d *dbtest.DB, role, sql string, args ...any) {
	t.Helper()
	wantPermissionDenied(t, statement(t, d, role, sql, args...), role, sql)
}

func wantPermissionDenied(t *testing.T, err error, role, sql string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Errorf("as %s, want permission denied, got %v:\n%s", role, err, sql)
		return
	}
	if pgErr.Code != "42501" || !strings.Contains(pgErr.Message, "permission denied") {
		t.Errorf("as %s, want permission denied, got %s: %s\n%s", role, pgErr.Code, pgErr.Message, sql)
	}
}

// privilegesSQL spells out what a role holds on a table: Select, Insert, Update,
// Delete, Truncate, References and triGger, in that order, as AURO-67's locked
// tests read it. The column-aware check is used wherever a privilege can be
// granted on one column.
const privilegesSQL = `
	SELECT concat(
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'SELECT') THEN 'S' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'INSERT') THEN 'I' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'UPDATE') THEN 'U' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'DELETE') THEN 'D' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'TRUNCATE') THEN 'T' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'REFERENCES') THEN 'R' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'TRIGGER') THEN 'G' END
	)`

func wantPrivileges(t *testing.T, d *dbtest.DB, role, table, want string) {
	t.Helper()
	if held := queryString(t, d, privilegesSQL, role, table); held != want {
		t.Errorf("%s on %s: holds %q, want %q", role, table, held, want)
	}
}
