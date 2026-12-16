//go:build acceptance

package registryapi

// The tests read the seed, and arrange the rows a scenario adds beyond it, with
// plain SQL through dbtest's Pool, the container's superuser. Rows are committed
// as auro_migrate, the owner of every table, because the reader sees them through
// connections of its own. Every name is qualified, every id is read as text, and
// every value is fictional Northwind data. The columns are AURO-67's contract.sql,
// as auro-67-data-model's locked contract_test.go lists them.
//
// A row with no key is observed, because a declared one must carry a key
// (data-model, "declared rows carry a key, observed rows need none"), and an
// observed row has a first_seen_at, as the Authorizer writes one.

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const (
	roleMigrate  = "auro_migrate"
	roleRegistry = "auro_registry"
)

// foundIssuer is the fictional issuer of the identities a scenario gives an
// observed agent.
const foundIssuer = "https://agents.northwind.test/found"

// asOwner runs fn as auro_migrate and commits it.
func asOwner(t *testing.T, d *dbtest.DB, fn func(ctx context.Context, tx pgx.Tx) error) {
	t.Helper()
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleMigrate); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
	if err != nil {
		t.Fatalf("as %s, committed: %v", roleMigrate, err)
	}
}

// ownerExec runs one statement as auro_migrate, commits it, and returns how many
// rows it touched.
func ownerExec(t *testing.T, d *dbtest.DB, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	asOwner(t, d, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("%w\n%s", err, sql)
		}
		n = tag.RowsAffected()
		return nil
	})
	return n
}

// allStrings runs a query on the pool and returns its one text column.
func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return out
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// nullable is s, or NULL when s is empty.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullTime is at, or NULL when at is zero.
func nullTime(at time.Time) any {
	if at.IsZero() {
		return nil
	}
	return at
}

// personNamed is the id of the one person in the database with display name name.
func (e *env) personNamed(t *testing.T, name string) string {
	t.Helper()
	found := allStrings(t, e.db, `
		SELECT id::text FROM registry.principal WHERE type = 'person' AND display_name = $1`, name)
	if len(found) != 1 {
		t.Fatalf("the seed holds %d people named %s, want 1", len(found), name)
	}
	return found[0]
}

// keyedAgents are the keys of the active agents and vendor agents that have one,
// from the sources named, or from every source when none is, in the database's
// own key order.
func (e *env) keyedAgents(t *testing.T, sources ...string) []string {
	t.Helper()
	if sources == nil {
		sources = []string{}
	}
	return allStrings(t, e.db, `
		SELECT key FROM registry.principal
		WHERE type IN ('agent', 'vendor_agent') AND status = 'active' AND key IS NOT NULL
		  AND (cardinality($1::text[]) = 0 OR source::text = ANY($1::text[]))
		ORDER BY key, id`, sources)
}

// systemID is the id of the system keyed key.
func (e *env) systemID(t *testing.T, key string) string {
	t.Helper()
	found := allStrings(t, e.db, `
		SELECT id::text FROM registry.resource WHERE type = 'system' AND key = $1`, key)
	if len(found) != 1 {
		t.Fatalf("the seed holds %d systems keyed %s, want 1", len(found), key)
	}
	return found[0]
}

// agentRow is one registry.principal row of type agent or vendor_agent. An empty
// key or name is NULL, and a zero firstSeenAt is now for an observed agent and
// NULL for any other. A retired one has its retired_at.
type agentRow struct {
	typ, key, name, source, status string
	firstSeenAt                    time.Time
}

func insertAgent(t *testing.T, d *dbtest.DB, r agentRow) string {
	t.Helper()
	id := newID()
	if r.typ == "" {
		r.typ = "agent"
	}
	if r.source == "" {
		r.source = "observed"
	}
	if r.status == "" {
		r.status = "active"
	}
	if r.firstSeenAt.IsZero() && r.source == "observed" {
		r.firstSeenAt = time.Now().UTC()
	}
	var retiredAt time.Time
	if r.status == "retired" {
		retiredAt = time.Now().UTC()
	}
	ownerExec(t, d, `
		INSERT INTO registry.principal
		  (id, type, key, display_name, source, status, first_seen_at, created_at, updated_at, retired_at)
		VALUES
		  ($1, $2::text::vocab.principal_type, $3, $4, $5::text::vocab.object_source, $6, $7, now(), now(), $8)`,
		id, r.typ, nullable(r.key), nullable(r.name), r.source, r.status, nullTime(r.firstSeenAt), nullTime(retiredAt))
	return id
}

// addObservedAgents commits n active observed agents with no key or name, and
// returns their ids.
func addObservedAgents(t *testing.T, d *dbtest.DB, n int) []string {
	t.Helper()
	var added []string
	asOwner(t, d, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			INSERT INTO registry.principal (id, type, source, status, first_seen_at, created_at, updated_at)
			SELECT gen_random_uuid(), 'agent', 'observed', 'active', now(), now(), now()
			FROM generate_series(1, $1::int)
			RETURNING id::text`, n)
		if err != nil {
			return err
		}
		added, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if len(added) != n {
		t.Fatalf("added %d observed agents, want %d", len(added), n)
	}
	return added
}

// identityRow is one registry.principal_identity row under foundIssuer.
type identityRow struct {
	id, principalID, subject string
	createdAt                time.Time
}

func insertIdentity(t *testing.T, d *dbtest.DB, r identityRow) {
	t.Helper()
	ownerExec(t, d, `
		INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
		VALUES ($1, $2, $3, $4, 'oidc', 'observed', $5)`,
		r.id, r.principalID, foundIssuer, r.subject, r.createdAt)
}

// resourceRow is one registry.resource row. An empty key, name or systemID is
// NULL, and an empty status is active.
type resourceRow struct {
	id, typ, key, name, systemID, status string
}

func insertResource(ctx context.Context, tx pgx.Tx, r resourceRow) error {
	source := "declared"
	var firstSeenAt time.Time
	if r.key == "" {
		source = "observed"
		firstSeenAt = time.Now().UTC()
	}
	if r.status == "" {
		r.status = "active"
	}
	var retiredAt time.Time
	if r.status == "retired" {
		retiredAt = time.Now().UTC()
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO registry.resource
		  (id, type, key, display_name, source, status, system_id, residency, first_seen_at,
		   created_at, updated_at, retired_at)
		VALUES
		  ($1, $2::text::vocab.resource_type, $3, $4, $5::text::vocab.object_source, $6, $7, 'CA', $8,
		   now(), now(), $9)`,
		r.id, r.typ, nullable(r.key), nullable(r.name), source, r.status, nullable(r.systemID),
		nullTime(firstSeenAt), nullTime(retiredAt))
	if err != nil {
		return fmt.Errorf("insert the %s %s: %w", r.typ, r.key, err)
	}
	return nil
}

// insertRoute gives the tool resource a registry.tool row, a gateway route of
// its own.
func insertRoute(ctx context.Context, tx pgx.Tx, toolID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO registry.tool (resource_id, connector, tool_name)
		VALUES ($1, $2, 'look_up_tenancy')`, toolID, "northwind-"+toolID)
	if err != nil {
		return fmt.Errorf("route the tool %s: %w", toolID, err)
	}
	return nil
}

// addTool commits an active tool resource keyed key in the system systemID, with
// a registry.tool row when routed is true, and returns its id.
func addTool(t *testing.T, d *dbtest.DB, systemID, key string, routed bool) string {
	t.Helper()
	id := newID()
	asOwner(t, d, func(ctx context.Context, tx pgx.Tx) error {
		if err := insertResource(ctx, tx, resourceRow{
			id: id, typ: "tool", key: key, name: "Look up a tenancy", systemID: systemID,
		}); err != nil {
			return err
		}
		if !routed {
			return nil
		}
		return insertRoute(ctx, tx, id)
	})
	return id
}

// mcpSystem is a system a scenario adds, with its one active tool.
type mcpSystem struct {
	key    string // "" is a system with no key, which is then observed
	status string // the system's own: "" is active
	routed bool   // whether its tool has a registry.tool row
}

// addSystems commits each system and its tool, in the order given, and returns
// the systems' ids in that order.
func addSystems(t *testing.T, d *dbtest.DB, systems []mcpSystem) []string {
	t.Helper()
	added := make([]string, 0, len(systems))
	asOwner(t, d, func(ctx context.Context, tx pgx.Tx) error {
		for _, s := range systems {
			id := newID()
			name := ""
			toolKey := "northwind-found-" + id + ".look-up-tenancy"
			if s.key != "" {
				name = "Northwind " + s.key
				toolKey = s.key + ".look-up-tenancy"
			}
			if err := insertResource(ctx, tx, resourceRow{
				id: id, typ: "system", key: s.key, name: name, status: s.status,
			}); err != nil {
				return err
			}
			toolID := newID()
			if err := insertResource(ctx, tx, resourceRow{
				id: toolID, typ: "tool", key: toolKey, name: "Look up a tenancy", systemID: id,
			}); err != nil {
				return err
			}
			if s.routed {
				if err := insertRoute(ctx, tx, toolID); err != nil {
					return err
				}
			}
			added = append(added, id)
		}
		return nil
	})
	return added
}
