//go:build acceptance

// Package datamodel holds the locked acceptance tests of AURO-67, written from the
// plan before any migration exists (ADR-007). They reach the database only through
// what design.md fixes: internal/db, internal/db/dbtest and plain SQL. Expected
// values are copied out of contract.sql, because the final PR archives that file.
// Every name is qualified, because a role keeps the session's search_path.
package datamodel

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const (
	roleMigrate    = "auro_migrate"
	roleRegistry   = "auro_registry"
	roleAuthorizer = "auro_authorizer"
)

// The SQLSTATEs behind the spec's wording. A row-level security violation is also
// 42501, so wantRLSViolation and wantPermissionDenied tell the two apart by message.
const (
	codeInsufficientPrivilege = "42501"
	codeInvalidEnumValue      = "22P02"
	codeRestrictViolation     = "23001"
	codeUniqueViolation       = "23505"
	codeCheckViolation        = "23514"
	codeForeignKeyViolation   = "23503"
	codeRaisedException       = "P0001"
)

// northwindIssuer is a fictional issuer for the rows a scenario builds itself.
const northwindIssuer = "https://auth.northwind.test/realms/auro"

var eightSchemas = []string{"vocab", "registry", "decisions", "approvals", "connect", "jobs", "auth", "evidence"}

var threeRoles = []string{roleMigrate, roleRegistry, roleAuthorizer}

const insertPrincipalSQL = `
	INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
	VALUES ($1, 'person', $2, 'Northwind Housing Officer', $3, 'active', now(), now())`

const insertIdentitySQL = `
	INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
	VALUES ($1, $2, $3, $4, 'oidc', $5, now())`

const insertResourceSQL = `
	INSERT INTO registry.resource (id, type, key, display_name, source, status, created_at, updated_at)
	VALUES ($1, 'model', $2, 'Northwind Tenancy Assistant', $3, 'active', now(), now())`

const insertModelApprovalSQL = `
	INSERT INTO registry.model_approval (id, resource_id, status, allowed_data_classes, effective_from)
	VALUES ($1, $2, 'approved', '{internal}', now())`

const insertMemberSQL = `
	INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
	VALUES ($1, $2, $3, $4, now())`

const insertApprovalSQL = `
	INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
	VALUES ($1, 'pending', now(), now() + interval '1 hour', $2, 'invoke', now(), now())`

const insertTokenSQL = `
	INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
	VALUES ($1, $2, sha256(convert_to($3, 'UTF8')), now(), now() + interval '1 hour')`

const insertDecisionSQL = `
	INSERT INTO decisions.decision
	  (id, seq, "at", entry_point, kind, actor_id, identification, action, result, reason)
	VALUES
	  ($1, nextval('decisions.decision_seq'), $2::timestamptz, 'gateway', 'decision', $3,
	   'signed', 'invoke', 'allow', 'northwind test decision')`

const partitionsSQL = `
	SELECT c.relname::text
	FROM pg_inherits i
	JOIN pg_class c ON c.oid = i.inhrelid
	WHERE i.inhparent = 'decisions.decision'::regclass
	ORDER BY 1`

// querier is what a pool and a transaction share, so a check can run inside an
// AsRole and see that transaction's work.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func selectStrings(ctx context.Context, q querier, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// wantCount returns an error unless the count query gives want. It returns rather
// than fails, so it can run inside an AsRole.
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

// mustExec runs setup on the pool, as the container's superuser, and commits it.
func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	got, err := selectStrings(t.Context(), d.Pool, sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return got
}

func countRows(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var got int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&got); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return got
}

// rowJSON is a whole row as text, for scenarios that end "the row is unchanged".
func rowJSON(t *testing.T, d *dbtest.DB, table, id string) string {
	t.Helper()
	var row string
	sql := "SELECT to_jsonb(r)::text FROM " + table + " r WHERE r.id = $1"
	if err := d.Pool.QueryRow(t.Context(), sql, id).Scan(&row); err != nil {
		t.Fatalf("read %s %s: %v", table, id, err)
	}
	return row
}

func wantRowUnchanged(t *testing.T, d *dbtest.DB, table, id, before string) {
	t.Helper()
	if got := rowJSON(t, d, table, id); got != before {
		t.Fatalf("%s %s changed:\nbefore %s\n after %s", table, id, before, got)
	}
}

func wantStrings(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// sameStrings is wantStrings for use inside an AsRole. It returns an error, because
// failing the test there would leave AsRole's transaction open.
func sameStrings(what string, got, want []string) error {
	if !slices.Equal(got, want) {
		return fmt.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
	return nil
}

// missingFrom returns the entries of a that b lacks.
func missingFrom(a, b []string) []string {
	var out []string
	for _, entry := range a {
		if !slices.Contains(b, entry) {
			out = append(out, entry)
		}
	}
	return out
}

func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}

// mustAsRole runs fn through AsRole and fails the test if it returns an error.
func mustAsRole(t *testing.T, d *dbtest.DB, role string, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := d.AsRole(t, role, fn); err != nil {
		t.Fatalf("as %s: %v", role, err)
	}
}

// commitAsRole runs fn as role and keeps the result, for scenarios where a later
// AsRole has to see the work. AsRole itself always rolls back.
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

func wantCode(t *testing.T, err error, code string) *pgconn.PgError {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("want SQLSTATE %s, got %v", code, err)
	}
	if pgErr.Code != code {
		t.Fatalf("want SQLSTATE %s, got %s: %s", code, pgErr.Code, pgErr.Message)
	}
	return pgErr
}

func wantPermissionDenied(t *testing.T, err error) {
	t.Helper()
	pgErr := wantCode(t, err, codeInsufficientPrivilege)
	if !strings.Contains(pgErr.Message, "permission denied") {
		t.Fatalf("want permission denied, got: %s", pgErr.Message)
	}
}

func wantRLSViolation(t *testing.T, err error) {
	t.Helper()
	pgErr := wantCode(t, err, codeInsufficientPrivilege)
	if !strings.Contains(pgErr.Message, "row-level security") {
		t.Fatalf("want a row-level security violation, got: %s", pgErr.Message)
	}
}

func wantUniqueViolation(t *testing.T, err error, constraint string) {
	t.Helper()
	pgErr := wantCode(t, err, codeUniqueViolation)
	if pgErr.ConstraintName != constraint {
		t.Fatalf("want a violation of %s, got %s: %s", constraint, pgErr.ConstraintName, pgErr.Message)
	}
}

// deniedAs runs one statement as role and wants permission denied.
func deniedAs(t *testing.T, d *dbtest.DB, role, sql string, args ...any) {
	t.Helper()
	wantPermissionDenied(t, statement(t, d, role, sql, args...))
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// newPrincipal commits a principal. An observed one has no key.
func newPrincipal(t *testing.T, d *dbtest.DB, source string) string {
	t.Helper()
	id := newID()
	var key any
	if source != "observed" {
		key = "person:northwind-" + id
	}
	mustExec(t, d, insertPrincipalSQL, id, key, source)
	return id
}

func newResource(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	id := newID()
	mustExec(t, d, insertResourceSQL, id, "model:northwind-"+id, "declared")
	return id
}

func newGroup(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	id := newID()
	mustExec(t, d, `
		INSERT INTO registry."group" (id, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, $2, 'Northwind Housing Officers', 'declared', 'active', now(), now())`,
		id, "group:northwind-"+id)
	return id
}

func newRule(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	id := newID()
	mustExec(t, d, `
		INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
		VALUES ($1, $2, 'custom', 'sha256:northwind', 'active', now(), now())`,
		id, "rule:northwind-"+id)
	return id
}

func newApproval(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	id := newID()
	mustExec(t, d, insertApprovalSQL, id, newPrincipal(t, d, "declared"))
	return id
}

func newToken(t *testing.T, d *dbtest.DB, approvalID string) string {
	t.Helper()
	id := newID()
	mustExec(t, d, insertTokenSQL, id, approvalID, newID())
	return id
}

func useToken(t *testing.T, d *dbtest.DB, tokenID string) {
	t.Helper()
	mustExec(t, d, `UPDATE approvals.token SET used_at = now(), used_by_decision_id = $2 WHERE id = $1`,
		tokenID, newID())
}

func newDecision(t *testing.T, d *dbtest.DB, at, actorID string) string {
	t.Helper()
	id := newID()
	mustExec(t, d, insertDecisionSQL, id, at, actorID)
	return id
}

// monthFromNow is the first instant, in UTC, of the month n months from now.
func monthFromNow(n int) time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
}

func partitionOf(month time.Time) string {
	return "decision_" + month.Format("2006_01")
}

// monthKey is a month as ensure_partitions returns it.
func monthKey(month time.Time) string {
	return month.Format("2006-01-02")
}

func midMonth(month time.Time) string {
	return month.AddDate(0, 0, 14).Format(time.RFC3339)
}

func partitionNames(ctx context.Context, q querier) ([]string, error) {
	return selectStrings(ctx, q, partitionsSQL)
}

// ensurePartitions calls the function and returns each month's state.
func ensurePartitions(ctx context.Context, q querier, monthsAhead int) (map[string]string, error) {
	rows, err := q.Query(ctx, `SELECT "month"::text, state FROM decisions.ensure_partitions($1)`, monthsAhead)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := map[string]string{}
	for rows.Next() {
		var month, state string
		if err := rows.Scan(&month, &state); err != nil {
			return nil, err
		}
		states[month] = state
	}
	return states, rows.Err()
}

func wantInPartition(t *testing.T, d *dbtest.DB, partition, id string) {
	t.Helper()
	if n := countRows(t, d, "SELECT count(*) FROM decisions."+partition+" WHERE id = $1", id); n != 1 {
		t.Fatalf("want decision %s in %s, found %d rows there", id, partition, n)
	}
}

// tableRow is one row of a table in the contract, and an update of that row. The
// inserts run in this order inside one transaction, which always rolls back, so the
// fixed ids can't collide with anything else.
type tableRow struct {
	table  string
	insert string
	update string
}

// everyRow holds one row for each table auro_registry can write: all but the log.
var everyRow = []tableRow{
	{
		`registry.apply`,
		`INSERT INTO registry.apply (id, commit_sha, started_at, status)
		 VALUES ('00000000-0000-4000-8000-000000000001', 'northwind-commit', now(), 'running')`,
		`UPDATE registry.apply SET status = 'applied' WHERE id = '00000000-0000-4000-8000-000000000001'`,
	},
	{
		`registry.principal`,
		`INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000002', 'person', 'person:northwind-fixture', 'declared', 'active', now(), now())`,
		`UPDATE registry.principal SET display_name = 'Northwind Housing Officer' WHERE id = '00000000-0000-4000-8000-000000000002'`,
	},
	{
		`registry.principal_identity`,
		`INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
		 VALUES ('00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000002',
		         'https://auth.northwind.test/realms/auro', 'northwind-fixture', 'oidc', 'declared', now())`,
		`UPDATE registry.principal_identity SET last_seen_at = now() WHERE id = '00000000-0000-4000-8000-000000000003'`,
	},
	{
		`registry."group"`,
		`INSERT INTO registry."group" (id, key, source, status, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000004', 'group:northwind-fixture', 'declared', 'active', now(), now())`,
		`UPDATE registry."group" SET display_name = 'Northwind Housing Officers' WHERE id = '00000000-0000-4000-8000-000000000004'`,
	},
	{
		`registry.group_mapping`,
		`INSERT INTO registry.group_mapping (group_id, issuer, claim_value)
		 VALUES ('00000000-0000-4000-8000-000000000004', 'https://auth.northwind.test/realms/auro', 'housing-officers')`,
		`UPDATE registry.group_mapping SET claim_value = 'housing-leads' WHERE group_id = '00000000-0000-4000-8000-000000000004'`,
	},
	{
		`registry.group_member`,
		`INSERT INTO registry.group_member (group_id, principal_id, source, seen_at)
		 VALUES ('00000000-0000-4000-8000-000000000004', '00000000-0000-4000-8000-000000000002', 'declared', now())`,
		`UPDATE registry.group_member SET seen_at = now() WHERE group_id = '00000000-0000-4000-8000-000000000004'`,
	},
	{
		`registry.resource`,
		`INSERT INTO registry.resource (id, type, key, source, status, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000005', 'model', 'model:northwind-fixture', 'declared', 'active', now(), now())`,
		`UPDATE registry.resource SET display_name = 'Northwind Tenancy Assistant' WHERE id = '00000000-0000-4000-8000-000000000005'`,
	},
	{
		`registry.model`,
		`INSERT INTO registry.model (resource_id, family, provider)
		 VALUES ('00000000-0000-4000-8000-000000000005', 'northwind-family', 'northwind-provider')`,
		`UPDATE registry.model SET version = '1' WHERE resource_id = '00000000-0000-4000-8000-000000000005'`,
	},
	{
		`registry.tool`,
		`INSERT INTO registry.tool (resource_id, connector, tool_name)
		 VALUES ('00000000-0000-4000-8000-000000000005', 'northwind-connector', 'lookup-tenancy')`,
		`UPDATE registry.tool SET tool_name = 'lookup-lease' WHERE resource_id = '00000000-0000-4000-8000-000000000005'`,
	},
	{
		`registry.model_approval`,
		`INSERT INTO registry.model_approval (id, resource_id, status, allowed_data_classes, effective_from)
		 VALUES ('00000000-0000-4000-8000-000000000007', '00000000-0000-4000-8000-000000000005', 'approved', '{internal}', now())`,
		`UPDATE registry.model_approval SET status = 'deprecated' WHERE id = '00000000-0000-4000-8000-000000000007'`,
	},
	{
		`registry.label`,
		`INSERT INTO registry.label (id, vendor, account_ref, external_id)
		 VALUES ('00000000-0000-4000-8000-000000000008', 'example-vendor', 'northwind', 'label-1')`,
		`UPDATE registry.label SET name = 'Northwind Confidential' WHERE id = '00000000-0000-4000-8000-000000000008'`,
	},
	{
		`registry.label_mapping`,
		`INSERT INTO registry.label_mapping (id, vendor, account_ref, external_id, data_class)
		 VALUES ('00000000-0000-4000-8000-000000000009', 'example-vendor', 'northwind', 'label-1', 'internal')`,
		`UPDATE registry.label_mapping SET data_class = 'pii' WHERE id = '00000000-0000-4000-8000-000000000009'`,
	},
	{
		`registry.rule`,
		`INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000010', 'rule:northwind-fixture', 'custom', 'sha256:northwind', 'active', now(), now())`,
		`UPDATE registry.rule SET description = 'Northwind fixture rule' WHERE id = '00000000-0000-4000-8000-000000000010'`,
	},
	{
		`registry.policy`,
		`INSERT INTO registry.policy (id, key, origin, status, content_hash, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000011', 'policy:northwind-fixture', 'custom', 'active', 'sha256:northwind', now(), now())`,
		`UPDATE registry.policy SET name = 'Northwind fixture policy' WHERE id = '00000000-0000-4000-8000-000000000011'`,
	},
	{
		`registry.policy_rule`,
		`INSERT INTO registry.policy_rule (policy_id, rule_id)
		 VALUES ('00000000-0000-4000-8000-000000000011', '00000000-0000-4000-8000-000000000010')`,
		`UPDATE registry.policy_rule SET position = 1 WHERE policy_id = '00000000-0000-4000-8000-000000000011'`,
	},
	{
		`registry.policy_scope`,
		`INSERT INTO registry.policy_scope (id, policy_id, target_kind)
		 VALUES ('00000000-0000-4000-8000-000000000012', '00000000-0000-4000-8000-000000000011', 'group')`,
		`UPDATE registry.policy_scope SET target_id = '00000000-0000-4000-8000-000000000004' WHERE id = '00000000-0000-4000-8000-000000000012'`,
	},
	{
		`jobs.job`,
		`INSERT INTO jobs.job (id, kind, status, created_at)
		 VALUES ('00000000-0000-4000-8000-000000000013', 'connect.sync', 'queued', now())`,
		`UPDATE jobs.job SET status = 'running' WHERE id = '00000000-0000-4000-8000-000000000013'`,
	},
	{
		`approvals.approval`,
		`INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000014', 'pending', now(), now() + interval '1 hour',
		         '00000000-0000-4000-8000-000000000002', 'invoke', now(), now())`,
		`UPDATE approvals.approval SET status = 'approved' WHERE id = '00000000-0000-4000-8000-000000000014'`,
	},
	{
		`approvals.approver`,
		`INSERT INTO approvals.approver (approval_id, principal_id, added_at)
		 VALUES ('00000000-0000-4000-8000-000000000014', '00000000-0000-4000-8000-000000000002', now())`,
		`UPDATE approvals.approver SET added_at = now() WHERE approval_id = '00000000-0000-4000-8000-000000000014'`,
	},
	{
		`approvals.token`,
		`INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000015', '00000000-0000-4000-8000-000000000014',
		         sha256('northwind-fixture'), now(), now() + interval '1 hour')`,
		`UPDATE approvals.token SET expires_at = now() + interval '2 hours' WHERE id = '00000000-0000-4000-8000-000000000015'`,
	},
	{
		`approvals.notification`,
		`INSERT INTO approvals.notification (id, approval_id, approver_id, channel, created_at)
		 VALUES ('00000000-0000-4000-8000-000000000016', '00000000-0000-4000-8000-000000000014',
		         '00000000-0000-4000-8000-000000000002', 'email', now())`,
		`UPDATE approvals.notification SET sent_at = now() WHERE id = '00000000-0000-4000-8000-000000000016'`,
	},
	{
		`connect.source`,
		`INSERT INTO connect.source (id, vendor, kind, account_ref, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000017', 'example-vendor', 'audit', 'northwind', now(), now())`,
		`UPDATE connect.source SET enabled = false WHERE id = '00000000-0000-4000-8000-000000000017'`,
	},
	{
		`connect.sync_run`,
		`INSERT INTO connect.sync_run (id, source_id, started_at, status)
		 VALUES ('00000000-0000-4000-8000-000000000018', '00000000-0000-4000-8000-000000000017', now(), 'running')`,
		`UPDATE connect.sync_run SET status = 'succeeded' WHERE id = '00000000-0000-4000-8000-000000000018'`,
	},
	{
		`connect.interaction`,
		`INSERT INTO connect.interaction (id, vendor, account_ref, thread_ref, message_ref, status, first_seen_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000019', 'example-vendor', 'northwind', 'thread-1', 'message-1',
		         'provisional', now(), now())`,
		`UPDATE connect.interaction SET status = 'confirmed' WHERE id = '00000000-0000-4000-8000-000000000019'`,
	},
	{
		`auth.session`,
		`INSERT INTO auth.session (id, principal_id, identity_id, created_at, expires_at)
		 VALUES ('\x01', '00000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-000000000003',
		         now(), now() + interval '1 hour')`,
		`UPDATE auth.session SET last_seen_at = now() WHERE id = '\x01'`,
	},
	{
		`evidence.pack`,
		`INSERT INTO evidence.pack (id, pack_key, period_start, period_end, status, created_at)
		 VALUES ('00000000-0000-4000-8000-000000000020', 'privacy-act', '2026-10-01', '2026-10-31', 'queued', now())`,
		`UPDATE evidence.pack SET status = 'generating' WHERE id = '00000000-0000-4000-8000-000000000020'`,
	},
	{
		`evidence.access_review`,
		`INSERT INTO evidence.access_review (id, period_start, period_end, status, created_at)
		 VALUES ('00000000-0000-4000-8000-000000000021', '2026-10-01', '2026-10-31', 'open', now())`,
		`UPDATE evidence.access_review SET status = 'signed_off' WHERE id = '00000000-0000-4000-8000-000000000021'`,
	},
}

func insertEveryRow(ctx context.Context, tx pgx.Tx) error {
	for _, row := range everyRow {
		if _, err := tx.Exec(ctx, row.insert); err != nil {
			return fmt.Errorf("insert into %s: %w", row.table, err)
		}
	}
	return nil
}
