//go:build acceptance

package sharedrules

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange registry rows with plain SQL through dbtest's Pool, the
// container's superuser, as AURO-19's locked tests do. Every name is qualified,
// and the tables and columns are AURO-67's contract.sql. Registry keys are bare,
// as the seed's are. Rows a test adds are active and carry the latest applied
// apply, as an apply would write them. A scope row fills target_value for
// principal_type and data_class, and target_id for group, principal and
// resource (design.md, "The snapshot").

// latestApply is the latest registry.apply with status applied.
const latestApply = `(SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1)`

// The seed's three policies, by registry.policy.key.
const (
	starterPolicy        = "privacy-act-starter"
	approvedModelsPolicy = "approved-models"
	northwindPolicy      = "northwind-access"
)

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

// execOne runs sql and fails the test unless it touched exactly one row, so a
// scenario's change can't silently miss the seed.
func execOne(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	tag, err := d.Pool.Exec(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
	if n := tag.RowsAffected(); n != 1 {
		t.Fatalf("setup touched %d rows, want 1: %s %v", n, sql, args)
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

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// resourceID is the id of the resource of that type and key, failing the test
// when the seed has none.
func resourceID(t *testing.T, d *dbtest.DB, typ, key string) string {
	t.Helper()
	return queryString(t, d, `
		SELECT id::text FROM registry.resource WHERE type = $1::text::vocab.resource_type AND key = $2`, typ, key)
}

// addPolicy inserts an active policy with no rules and no scope. A scenario
// then gives it rules with holdRule and addRule, and a scope with addScopeValue
// and addScopeTarget.
func addPolicy(t *testing.T, d *dbtest.DB, key, name, origin string) {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.policy
		  (id, key, name, origin, version, status, content_hash, last_apply_id, created_at, updated_at)
		VALUES
		  ($1, $2, $3, $4, '0.1.0', 'active',
		   'sha256:' || encode(sha256(convert_to($2::text, 'UTF8')), 'hex'),
		   `+latestApply+`, now(), now())`,
		newUUID(), key, name, origin)
}

// holdRule puts a rule the seed already holds in one more policy, after that
// policy's other rules. The rule's own row doesn't change, so it is one rule
// held by several policies.
func holdRule(t *testing.T, d *dbtest.DB, policy, ruleKey string) {
	t.Helper()
	execOne(t, d, `
		INSERT INTO registry.policy_rule (policy_id, rule_id, position)
		SELECT p.id, r.id, coalesce((SELECT max(pr.position) FROM registry.policy_rule pr WHERE pr.policy_id = p.id), 0) + 1
		FROM registry.policy p CROSS JOIN registry.rule r
		WHERE p.key = $1 AND r.key = $2 AND r.status = 'active'`, policy, ruleKey)
}

// policiesHolding is the keys of the active policies that hold a rule, sorted
// and joined with commas.
func policiesHolding(t *testing.T, d *dbtest.DB, ruleKey string) string {
	t.Helper()
	return queryString(t, d, `
		SELECT coalesce(string_agg(p.key, ',' ORDER BY p.key), '')
		FROM registry.policy_rule pr
		JOIN registry.policy p ON p.id = pr.policy_id
		JOIN registry.rule r ON r.id = pr.rule_id
		WHERE r.key = $1 AND p.status = 'active'`, ruleKey)
}

// rule is a registry.rule row a scenario adds to one policy. source is the
// whole Cedar policy, annotations included, as apply writes it to condition.
type rule struct {
	policy string // registry.policy.key
	key    string
	origin string // auro_default or custom
	action string // the scope's one action
	effect string // allow, deny, require_approval or route
	rule   string // the @rule sentence
	source string
}

// addRule inserts r as an active rule, and adds it to its policy after the
// policy's other rules. It is in no other policy.
func addRule(t *testing.T, d *dbtest.DB, r rule) {
	t.Helper()
	id := newUUID()
	mustExec(t, d, `
		INSERT INTO registry.rule
		  (id, key, origin, action, effect, condition, description, content_hash, status,
		   last_apply_id, created_at, updated_at)
		VALUES
		  ($1, $2, $3, $4::text::vocab.action, $5::text::vocab.effect, $6::text, $7,
		   'sha256:' || encode(sha256(convert_to($6::text, 'UTF8')), 'hex'), 'active',
		   `+latestApply+`, now(), now())`,
		id, r.key, r.origin, r.action, r.effect, r.source, r.rule)
	execOne(t, d, `
		INSERT INTO registry.policy_rule (policy_id, rule_id, position)
		SELECT p.id, $2, coalesce((SELECT max(pr.position) FROM registry.policy_rule pr WHERE pr.policy_id = p.id), 0) + 1
		FROM registry.policy p WHERE p.key = $1`, r.policy, id)
}

// addScopeValue adds a scope row to a policy whose target_value is value, as a
// principal_type or data_class row is, and returns the row's id.
func addScopeValue(t *testing.T, d *dbtest.DB, policy, kind, value string) string {
	t.Helper()
	id := newUUID()
	execOne(t, d, `
		INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_value)
		SELECT $1, p.id, $3, $4 FROM registry.policy p WHERE p.key = $2`, id, policy, kind, value)
	return id
}

// addScopeTarget adds a scope row to a policy whose target_id is targetID, as a
// group, principal or resource row is, and returns the row's id.
func addScopeTarget(t *testing.T, d *dbtest.DB, policy, kind, targetID string) string {
	t.Helper()
	id := newUUID()
	execOne(t, d, `
		INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_id)
		SELECT $1, p.id, $3, $4 FROM registry.policy p WHERE p.key = $2`, id, policy, kind, targetID)
	return id
}

// scopeSQL lists a policy's scope rows as kind=value, where value is
// target_value or else target_id, sorted and joined with commas.
const scopeSQL = `
	SELECT coalesce(string_agg(v, ',' ORDER BY v), '')
	FROM (
	  SELECT s.target_kind || '=' || coalesce(s.target_value, s.target_id::text, '') AS v
	  FROM registry.policy_scope s
	  JOIN registry.policy p ON p.id = s.policy_id
	  WHERE p.key = $1
	) scope_rows`

// scopeOf is a policy's scope rows, as scopeSQL lists them. "" is no scope.
func scopeOf(t *testing.T, d *dbtest.DB, policy string) string {
	t.Helper()
	return queryString(t, d, scopeSQL, policy)
}

// scopeOfAfter is scopeOf for a cleanup, whose test context has ended.
func scopeOfAfter(ctx context.Context, d *dbtest.DB, policy string) (string, error) {
	var s string
	err := d.Pool.QueryRow(ctx, scopeSQL, policy).Scan(&s)
	return s, err
}
