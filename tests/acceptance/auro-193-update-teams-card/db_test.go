//go:build acceptance

package updatecard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, except where a row is written as the role that would
// write it. Every name is qualified, and every id is passed and read as text.
// approvals.notification.update_sent_at is design.md's migration.

// roleAuthorizer is the Authorizer's role, which opens approvals.
const roleAuthorizer = "auro_authorizer"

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

// setSeedIssuer makes the Northwind seed put its people under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = `+sqlLiteral(issuer))
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// packOf is the id of the pack that holds the rule keyed rule.
func packOf(t *testing.T, d *dbtest.DB, rule string) uuid.UUID {
	t.Helper()
	return queryID(t, d, `
		SELECT p.id::text FROM registry.policy p
		JOIN registry.policy_rule pr ON pr.policy_id = p.id
		JOIN registry.rule r ON r.id = pr.rule_id
		WHERE r.key = $1::text
		ORDER BY p.key LIMIT 1`, rule)
}

// approvers is the approval's pool, as principal ids, sorted.
func (e *env) approvers(t *testing.T, approval uuid.UUID) []string {
	t.Helper()
	return sorted(allStrings(t, e.db, `
		SELECT principal_id::text FROM approvals.approver WHERE approval_id = $1::uuid`, approval.String()))
}

// joinGroup adds a declared membership of person in group until the test ends,
// as AURO-28's locked harness does.
func (e *env) joinGroup(t *testing.T, person, group string) {
	t.Helper()
	mustExec(t, e.db, `
		INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
		SELECT g.id, p.id, 'declared'::vocab.object_source, ''::text, now()
		FROM registry."group" g, registry.principal p
		WHERE g.key = $1::text AND p.key = $2::text`, group, person)
	t.Cleanup(func() {
		_, _ = e.db.Pool.Exec(context.Background(), `
			DELETE FROM registry.group_member m
			USING registry."group" g, registry.principal p
			WHERE m.group_id = g.id AND m.principal_id = p.id
			  AND g.key = $1::text AND p.key = $2::text AND m.source = 'declared'`, group, person)
	})
}

// statusOf is the approval's status.
func (e *env) statusOf(t *testing.T, approval uuid.UUID) string {
	t.Helper()
	return queryString(t, e.db, `SELECT status::text FROM approvals.approval WHERE id = $1::uuid`, approval.String())
}

// expiresAt is the approval's expires_at.
func (e *env) expiresAt(t *testing.T, approval uuid.UUID) time.Time {
	t.Helper()
	var at time.Time
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT expires_at FROM approvals.approval WHERE id = $1::uuid`, approval.String()).Scan(&at)
	if err != nil {
		t.Fatalf("read approval %s's expires_at: %v", approval, err)
	}
	return at
}

// notificationRow is one approvals.notification row. A null column is nil.
type notificationRow struct {
	id, approver              string
	sentAt, deliveredAt       *time.Time
	respondedAt, updateSentAt *time.Time
}

// notificationsOf are the approval's approvals.notification rows.
func (e *env) notificationsOf(t *testing.T, approval uuid.UUID) []notificationRow {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), `
		SELECT id::text, approver_id::text, sent_at, delivered_at, responded_at, update_sent_at
		FROM approvals.notification WHERE approval_id = $1::uuid
		ORDER BY created_at, id`, approval.String())
	if err != nil {
		t.Fatalf("read approval %s's notifications: %v", approval, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (notificationRow, error) {
		var n notificationRow
		err := row.Scan(&n.id, &n.approver, &n.sentAt, &n.deliveredAt, &n.respondedAt, &n.updateSentAt)
		return n, err
	})
	if err != nil {
		t.Fatalf("read approval %s's notifications: %v", approval, err)
	}
	return out
}

// notificationOf is the approval's one notification to approver, failing the
// test unless there is exactly one.
func (e *env) notificationOf(t *testing.T, approval, approver uuid.UUID) notificationRow {
	t.Helper()
	var mine []notificationRow
	for _, row := range e.notificationsOf(t, approval) {
		if strings.EqualFold(row.approver, approver.String()) {
			mine = append(mine, row)
		}
	}
	if len(mine) != 1 {
		t.Fatalf("%d approvals.notification rows of approval %s are to %s, want exactly 1: %+v",
			len(mine), approval, approver, mine)
	}
	return mine[0]
}

// refsAre reports whether a notification's refs are the JSON want, as jsonb
// compares them, and returns what they are.
func (e *env) refsAre(t *testing.T, notification, want string) (bool, string) {
	t.Helper()
	var match bool
	var got string
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT refs = $2::text::jsonb, refs::text FROM approvals.notification WHERE id::text = $1`,
		notification, want).Scan(&match, &got)
	if err != nil {
		t.Fatalf("read notification %s's refs: %v", notification, err)
	}
	return match, got
}

// uuidOf is s as an id.
func uuidOf(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("%q is not an id: %v", s, err)
	}
	return id
}

// pendingDecision is scene 4's pending decision row, o, as AURO-30 writes it
// beside Open in the same transaction, with refs and findings as given, in JSON.
func pendingDecision(o approvals.Opening, refs, findings string) func(context.Context, pgx.Tx) error {
	return func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO decisions.decision
			  (id, seq, "at", entry_point, kind, actor_id, identification, action, resource_id, result, reason,
			   reason_code, winning_rule_id, winning_policy_id, apply_id, approval_id, refs, findings)
			VALUES
			  ($1::uuid, nextval('decisions.decision_seq'), $2::timestamptz, 'hook', 'decision', $3::uuid, 'signed',
			   'write', $4::uuid, 'pending', $5::text, 'approval_required', $6::uuid, $7::uuid, $8::uuid, $9::uuid,
			   $10::text::jsonb, $11::text::jsonb)`,
			o.PendingDecisionID.String(), o.RequestedAt, o.ActorID.String(), o.ResourceID.String(), o.Reason,
			o.RuleID.String(), o.PolicyID.String(), o.ApplyID.String(), o.ID.String(), refs, findings)
		return err
	}
}
