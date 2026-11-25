//go:build acceptance

package notifyrequester

import (
	"context"
	"fmt"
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
// approvals.requester_notice is design.md's migration.

// roleAuthorizer is the Authorizer's role, which opens approvals and uses tokens.
const roleAuthorizer = "auro_authorizer"

// fixtureReason is the description of the gate addUpdatesGate adds, when the
// registry doesn't hold it already.
const fixtureReason = "Updating a case needs a Finance lead's approval."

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

// addUpdateCase adds the case system's update_case tool as AURO-107's seed
// declares it, unless the seed already has it, as AURO-30's locked harness adds
// it: a resource of type tool under the system case-system, keyed in the seed's
// kebab case, and its registry.tool row with the connector's own names.
func addUpdateCase(t *testing.T, d *dbtest.DB) {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.resource (id, type, key, display_name, source, status, system_id, created_at, updated_at)
		SELECT $1::uuid, 'tool', $2::text, 'Update a case', 'seeded', 'active', s.id, now(), now()
		FROM registry.resource s
		WHERE s.type = 'system' AND s.key = $3::text
		ON CONFLICT DO NOTHING`,
		newID().String(), keyUpdateCase, keyCaseSystem)
	mustExec(t, d, `
		INSERT INTO registry.tool (resource_id, connector, tool_name)
		SELECT r.id, $2::text, $3::text FROM registry.resource r WHERE r.key = $1::text
		ON CONFLICT DO NOTHING`,
		keyUpdateCase, toolConnector, toolUpdateCase)
}

// addUpdatesGate adds AURO-107's gate, case-updates-need-approval, unless the
// registry already holds it, in the pack that holds case-writes-need-approval,
// as AURO-30's locked harness adds it.
func addUpdatesGate(t *testing.T, d *dbtest.DB) {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.rule (id, key, origin, action, effect, description, content_hash, status,
		  last_apply_id, created_at, updated_at)
		SELECT $1::uuid, $2::text, w.origin, 'call', 'require_approval', $3::text, $4::text, 'active',
		  w.last_apply_id, now(), now()
		FROM registry.rule w
		WHERE w.key = $5::text
		ON CONFLICT DO NOTHING`,
		newID().String(), keyUpdatesGate, fixtureReason, "acceptance-"+randomHex(16), keyWritesGate)
	mustExec(t, d, `
		INSERT INTO registry.policy_rule (policy_id, rule_id)
		SELECT pr.policy_id, u.id
		FROM registry.rule u, registry.rule w
		JOIN registry.policy_rule pr ON pr.rule_id = w.id
		WHERE u.key = $1::text AND w.key = $2::text
		  AND NOT EXISTS (SELECT FROM registry.policy_rule x WHERE x.rule_id = u.id)
		ON CONFLICT DO NOTHING`,
		keyUpdatesGate, keyWritesGate)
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
		SELECT principal_id::text FROM approvals.approver WHERE approval_id = $1`, approval.String()))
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

// noticeRow is one approvals.requester_notice row. A null column is nil.
type noticeRow struct {
	id, approval, person string
	channel              *string
	refs                 string
	sentAt, deliveredAt  *time.Time
	createdAt            time.Time
}

// noticesOf are the approval's approvals.requester_notice rows.
func (e *env) noticesOf(t *testing.T, approval uuid.UUID) []noticeRow {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), `
		SELECT id::text, approval_id::text, person_id::text, channel, refs::text, sent_at, delivered_at, created_at
		FROM approvals.requester_notice WHERE approval_id = $1`, approval.String())
	if err != nil {
		t.Fatalf("read the approval's requester notices: %v", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (noticeRow, error) {
		var n noticeRow
		err := row.Scan(&n.id, &n.approval, &n.person, &n.channel, &n.refs, &n.sentAt, &n.deliveredAt, &n.createdAt)
		return n, err
	})
	if err != nil {
		t.Fatalf("read the approval's requester notices: %v", err)
	}
	return out
}

// onlyNotice is the approval's one requester notice, failing the test unless
// there is exactly one.
func (e *env) onlyNotice(t *testing.T, approval uuid.UUID) noticeRow {
	t.Helper()
	rows := e.noticesOf(t, approval)
	if len(rows) != 1 {
		t.Fatalf("%d approvals.requester_notice rows hold approval %s, want exactly 1: %+v", len(rows), approval, rows)
	}
	return rows[0]
}

// refsAre reports whether a requester notice's refs are the JSON want, as jsonb
// compares them, and returns what they are.
func (e *env) refsAre(t *testing.T, notice, want string) (bool, string) {
	t.Helper()
	var match bool
	var got string
	err := e.db.Pool.QueryRow(t.Context(), `
		SELECT refs = $2::text::jsonb, refs::text FROM approvals.requester_notice WHERE id::text = $1`,
		notice, want).Scan(&match, &got)
	if err != nil {
		t.Fatalf("read the requester notice's refs: %v", err)
	}
	return match, got
}

// useToken uses the approval's token as the Authorizer does when the person asks
// again (AURO-30): as auro_authorizer, the two columns it may update, committed.
func (e *env) useToken(t *testing.T, approval uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, e.db.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleAuthorizer); err != nil {
			return err
		}
		return execOne(ctx, tx, `
			UPDATE approvals.token SET used_at = $2::timestamptz, used_by_decision_id = $3::uuid
			WHERE approval_id = $1::uuid AND used_at IS NULL`,
			approval.String(), e.clock.Now(), newID().String())
	})
	if err != nil {
		t.Fatalf("setup: use approval %s's token as %s: %v", approval, roleAuthorizer, err)
	}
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

// mayasPendingDecision is the pending decision row of Maya's approval, o, as
// AURO-30 writes it beside Open in the same transaction, with refs and findings
// as given, in JSON.
func mayasPendingDecision(o approvals.Opening, refs, findings string) func(context.Context, pgx.Tx) error {
	return func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO decisions.decision
			  (id, seq, "at", entry_point, kind, actor_id, on_behalf_of_id, identification, action, resource_id,
			   result, reason, reason_code, winning_rule_id, winning_policy_id, apply_id, approval_id, refs, findings)
			VALUES
			  ($1::uuid, nextval('decisions.decision_seq'), $2::timestamptz, 'gateway', 'decision', $3::uuid, $4::uuid,
			   'signed', 'call', $5::uuid, 'pending', $6::text, 'approval_required', $7::uuid, $8::uuid, $9::uuid,
			   $10::uuid, $11::text::jsonb, $12::text::jsonb)`,
			o.PendingDecisionID.String(), o.RequestedAt, o.ActorID.String(), o.OnBehalfOfID.String(), o.ResourceID.String(),
			o.Reason, o.RuleID.String(), o.PolicyID.String(), o.ApplyID.String(), o.ID.String(), refs, findings)
		return err
	}
}
