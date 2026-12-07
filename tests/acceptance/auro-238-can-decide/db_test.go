//go:build acceptance

package candecide

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, except where Open writes as auro_authorizer. Every name
// is qualified, and every id is passed and read as text.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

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

// setSeedIssuer makes the Northwind seed put its people under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = `+
		"'"+strings.ReplaceAll(issuer, "'", "''")+"'")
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

// state is an approval's row as canDecide's rule reads it, for failure
// messages: its status, its expires_at beside the database's now, and its pool,
// each member with its type and status.
func (e *env) state(t *testing.T, approval uuid.UUID) string {
	t.Helper()
	rows := allStrings(t, e.db, `
		SELECT format('status %s, expires_at %s, now %s, pool [%s]', a.status, a.expires_at, now(),
		  coalesce((
		    SELECT string_agg(format('%s %s %s', coalesce(p.key, p.id::text), p.type, p.status), ', '
		                      ORDER BY p.key)
		    FROM approvals.approver ap
		    JOIN registry.principal p ON p.id = ap.principal_id
		    WHERE ap.approval_id = a.id), ''))
		FROM approvals.approval a WHERE a.id = $1::uuid`, approval.String())
	if len(rows) == 0 {
		return "no approvals.approval row holds its id"
	}
	return rows[0]
}

// statusOf is an approval's status.
func (e *env) statusOf(t *testing.T, approval uuid.UUID) string {
	t.Helper()
	return queryString(t, e.db, `SELECT status::text FROM approvals.approval WHERE id = $1::uuid`, approval.String())
}

// wantInPool fails the test, as setup, unless person is in approval's pool.
func (e *env) wantInPool(t *testing.T, approval, person uuid.UUID, key string) {
	t.Helper()
	pool := allStrings(t, e.db, `
		SELECT principal_id::text FROM approvals.approver WHERE approval_id = $1::uuid`, approval.String())
	if !slices.ContainsFunc(pool, func(id string) bool { return strings.EqualFold(id, person.String()) }) {
		t.Fatalf("setup: %s isn't in the pool approvals.Open built for approval %s (%s)", key, approval, e.state(t, approval))
	}
}

// activePeople are the keys of the active people in a group.
func (e *env) activePeople(t *testing.T, group string) []string {
	t.Helper()
	return allStrings(t, e.db, `
		SELECT DISTINCT coalesce(p.key, p.id::text)
		FROM registry.group_member m
		JOIN registry."group" g ON g.id = m.group_id
		JOIN registry.principal p ON p.id = m.principal_id
		WHERE g.key = $1::text AND p.type = 'person' AND p.status = 'active'`, group)
}

// joinGroup adds a declared membership of person in group until the test ends,
// as AURO-28's locked harness adds one.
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

// pendingDecisionOf is the id of the pending decision that links to approval,
// failing the test unless there is exactly one.
func (e *env) pendingDecisionOf(t *testing.T, approval uuid.UUID) string {
	t.Helper()
	ids := allStrings(t, e.db, `
		SELECT id::text FROM decisions.decision WHERE approval_id = $1::uuid AND result = 'pending'`,
		approval.String())
	if len(ids) != 1 {
		t.Fatalf("setup: %d pending decisions link to approval %s, want exactly one: %q", len(ids), approval, ids)
	}
	return ids[0]
}

// expireWithoutSweep sets a pending approval's expires_at to one minute before
// the database's now, and leaves its status pending, as a row looks before the
// notifier's tick has run ExpireDue.
func (e *env) expireWithoutSweep(t *testing.T, approval uuid.UUID) {
	t.Helper()
	tag, err := e.db.Pool.Exec(t.Context(), `
		UPDATE approvals.approval SET expires_at = now() - interval '1 minute'
		WHERE id = $1::uuid AND status = 'pending'`, approval.String())
	if err != nil {
		t.Fatalf("setup: move approval %s's expires_at to a minute ago: %v", approval, err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("setup: moving approval %s's expires_at touched %d rows, want its one pending row", approval, tag.RowsAffected())
	}
}

// insertFromBefore inserts a pending approval as a row written before AURO-238
// holds it: the statement names no approver_group_id. Its pool is Jordan Blake.
// It returns its id.
func (e *env) insertFromBefore(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	id := newID()
	at := time.Now().UTC().Truncate(time.Second)
	err := pgx.BeginFunc(ctx, e.db.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, resource_id,
			  rule_id, policy_id, apply_id, context, created_at, updated_at)
			VALUES ($1::uuid, 'pending', $2::timestamptz, $3::timestamptz, $4::uuid, $5::text::vocab.action, $6::uuid,
			  $7::uuid, $8::uuid, $9::uuid, jsonb_build_object('reason', $10::text), $2::timestamptz, $2::timestamptz)`,
			id.String(), at, at.Add(gateExpires), e.ids.intakeAgent.String(), sceneAction, e.ids.caseSystem.String(),
			e.ids.writesRule.String(), e.ids.writesPolicy.String(), e.ids.apply.String(), sceneReason); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO approvals.approver (approval_id, principal_id, added_at)
			VALUES ($1::uuid, $2::uuid, $3::timestamptz)`,
			id.String(), e.ids.jordan.String(), at)
		return err
	})
	if err != nil {
		t.Fatalf("setup: insert a pending approval with no approver_group_id, and Jordan Blake as its pool: %v", err)
	}
	return id
}
