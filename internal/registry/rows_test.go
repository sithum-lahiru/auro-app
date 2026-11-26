package registry_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// rows adds what a console test needs (AURO-162), as the database owner, as the
// seed does.
type rows struct {
	t *testing.T
	d *dbtest.DB
}

func (r rows) exec(sql string, args ...any) {
	r.t.Helper()
	if _, err := r.d.Pool.Exec(r.t.Context(), sql, args...); err != nil {
		r.t.Fatal(err)
	}
}

// policy adds a custom policy with key and status, and returns its id. mapsTo nil
// leaves maps_to NULL.
func (r rows) policy(key, status string, mapsTo []string) uuid.UUID {
	r.t.Helper()
	return r.policyFrom("custom", key, status, mapsTo)
}

// policyFrom is policy with an origin, auro_default or custom.
func (r rows) policyFrom(origin, key, status string, mapsTo []string) uuid.UUID {
	r.t.Helper()
	id := uuid.New()
	r.exec(`INSERT INTO registry.policy (id, key, origin, version, maps_to, status, content_hash, created_at, updated_at)
		VALUES ($1, $2, $3, '0.1.0', $4, $5, 'test', now(), now())`, id, key, origin, mapsTo, status)
	return id
}

// rule adds an active rule with key and no action, effect, condition or
// description.
func (r rows) rule(key string) uuid.UUID {
	r.t.Helper()
	id := uuid.New()
	r.exec(`INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
		VALUES ($1, $2, 'custom', 'test', 'active', now(), now())`, id, key)
	return id
}

func ptr[T any](v T) *T { return &v }

// hold puts a rule in a policy at position, or with no position when it's nil.
func (r rows) hold(policy, rule uuid.UUID, position *int32) {
	r.t.Helper()
	r.exec(`INSERT INTO registry.policy_rule (policy_id, rule_id, position) VALUES ($1, $2, $3)`, policy, rule, position)
}

// principal adds a principal of type, with key, source and status. key "" leaves
// it NULL, as an observed principal has.
func (r rows) principal(typ, key, source, status string) {
	r.t.Helper()
	var k *string
	if key != "" {
		k = &key
	}
	r.exec(`INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
		VALUES ($1, $2::vocab.principal_type, $3, $4::vocab.object_source, $5, now(), now())`, uuid.New(), typ, k, source, status)
}

func (r rows) idOf(table, key string) uuid.UUID {
	r.t.Helper()
	var id uuid.UUID
	if err := r.d.Pool.QueryRow(r.t.Context(), `SELECT id FROM registry.`+table+` WHERE key = $1`, key).Scan(&id); err != nil {
		r.t.Fatalf("%s %s: %v", table, key, err)
	}
	return id
}
