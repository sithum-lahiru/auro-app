//go:build acceptance

package cedarevaluator

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange registry rows with plain SQL through dbtest's Pool, the
// container's superuser, as design.md says. Every name is qualified, and the
// tables and columns are AURO-67's contract.sql. Registry keys are bare, as the
// seed's are: model-x, applicant-files, intake-agent, finance-leads. Rows a test
// adds are declared and active, which is what "registered" means (AURO-89), and
// carry the latest applied apply, as an apply would write them.

// latestApply is the latest registry.apply with status applied.
const latestApply = `(SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1)`

// The three policies this plan's seed holds, by registry.policy.key.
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

// resource is a registry.resource row a scenario adds.
type resource struct {
	typ         string // model, data_source, tool or system
	key         string
	system      string // the key of the system it belongs to, or ""
	dataClasses string // a Postgres array literal, such as {public}
	residency   string
}

// addResource inserts r as declared and active, with coverage empty and no
// attributes, so a data source declares no purposes. It returns the row's id.
func addResource(t *testing.T, d *dbtest.DB, r resource) string {
	t.Helper()
	var systemID any
	if r.system != "" {
		systemID = resourceID(t, d, "system", r.system)
	}
	id := newUUID()
	mustExec(t, d, `
		INSERT INTO registry.resource
		  (id, type, key, display_name, source, status, system_id, data_classes, residency, coverage,
		   attributes, last_apply_id, created_at, updated_at)
		VALUES
		  ($1, $2::text::vocab.resource_type, $3, $4, 'declared', 'active', $5, $6::text::vocab.data_class[], $7, '{}',
		   '{}', `+latestApply+`, now(), now())`,
		id, r.typ, r.key, "Northwind "+r.key, systemID, r.dataClasses, r.residency)
	return id
}

// addModel registers a model with its registry.model row. When allowed isn't
// empty, it also gives the model a current approval with status approved for
// those data classes, a Postgres array literal such as {internal,public}.
func addModel(t *testing.T, d *dbtest.DB, key, residency, allowed string) {
	t.Helper()
	id := addResource(t, d, resource{typ: "model", key: key, dataClasses: "{}", residency: residency})
	mustExec(t, d, `
		INSERT INTO registry.model (resource_id, family, provider)
		VALUES ($1, 'northwind-family', 'northwind-provider')`, id)
	if allowed == "" {
		return
	}
	mustExec(t, d, `
		INSERT INTO registry.model_approval (id, resource_id, status, allowed_data_classes, apply_id, effective_from)
		VALUES ($1, $2, 'approved', $3::text::vocab.data_class[], `+latestApply+`, now())`,
		newUUID(), id, allowed)
}

// addPublicNotices registers data_source:public-notices in system:case-system,
// holding public data, with no purposes.
func addPublicNotices(t *testing.T, d *dbtest.DB) {
	t.Helper()
	addResource(t, d, resource{
		typ: "data_source", key: "public-notices", system: "case-system",
		dataClasses: "{public}", residency: "CA",
	})
}

// rule is a registry.rule row a scenario adds to one of the seed's policies.
// source is the whole Cedar policy, annotations included, as apply writes it to
// condition.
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
// policy's other rules.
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

// ruleCondition is a rule's Cedar source, failing the test when the seed has no
// rule with that key or its condition is empty.
func ruleCondition(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	condition := queryString(t, d, `SELECT coalesce(condition, '') FROM registry.rule WHERE key = $1`, key)
	if condition == "" {
		t.Fatalf("the seed's rule %s has no condition, want its Cedar source", key)
	}
	return condition
}

// editRule rewrites a rule's condition with a Postgres regular expression, and
// fails the test unless the rule exists and its text changed. It returns the
// condition as it was.
func editRule(t *testing.T, d *dbtest.DB, key, pattern, replacement string) string {
	t.Helper()
	before := ruleCondition(t, d, key)
	after := queryString(t, d, `
		UPDATE registry.rule SET condition = regexp_replace(condition, $2, $3, 'g')
		WHERE key = $1 RETURNING condition`, key, pattern, replacement)
	if after == before {
		t.Fatalf("setup: the rule %s's condition has nothing matching %s:\n%s", key, pattern, before)
	}
	return before
}

// rowJSON is a whole row as text, so a test can put it back exactly as it was.
func rowJSON(ctx context.Context, d *dbtest.DB, table, key string) (string, error) {
	var row string
	err := d.Pool.QueryRow(ctx, `SELECT to_jsonb(r)::text FROM `+table+` r WHERE r.key = $1`, key).Scan(&row)
	return row, err
}
