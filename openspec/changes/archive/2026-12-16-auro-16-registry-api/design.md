# Design: AURO-16 serve the agents and MCP servers

## Context

AURO-208 fixed the shapes, and wrote what each field means in the TypeSpec doc comments of `api/typespec/console.tsp`. Its decision 1 leaves the behaviour to the ticket that serves the operations, as a spec delta and tests of its own. This is that ticket for `Agents_list` and `McpServers_list`.

The handlers follow `PoliciesList` (AURO-162): `internal/api` decodes and maps, `internal/registry` reads through `sqlc`, and paging takes one more row than `limit` to know whether there's a next page.

## Interfaces

No TypeSpec or `.proto` diff. The operations are AURO-208's, unchanged:

```tsp
// api/typespec/console.tsp, as on develop
@route("agents") interface Agents {
  @get list(...PageParams, @query(#{ explode: true }) source?: ObjectSource[]): AgentSummaryPage | ProblemResponse;
}
@route("mcp-servers") interface McpServers {
  @get list(...PageParams): McpServerSummaryPage | ProblemResponse;
}
```

The Go seams this change adds, for the reviewer to check against the layers in `internal/CLAUDE.md`:

```go
// internal/page/keyid.go
// KeyIDCursor is a position in a list ordered by a key that may be absent, then
// by id, with keyless rows last.
type KeyIDCursor struct {
	Key *string // nil once the page has reached the keyless rows
	ID  uuid.UUID
}
func (c KeyIDCursor) String() string        // base64url, no padding, of "kid:<id>" or "kid:<id>:<key>"
func ParseKeyID(s string) (KeyIDCursor, error) // ErrInvalid for anything else, a KeyCursor or a Cursor included

// internal/registry/reader.go
type AgentSummary struct {
	ID          uuid.UUID
	Type        string
	Key         *string
	DisplayName *string
	ExternalID  *string
	Owner       *PrincipalRef
	Source      string
	FirstSeenAt *time.Time
}
type McpServerSummary struct {
	ID          uuid.UUID
	Key         *string
	DisplayName *string
	Owner       *PrincipalRef
	Source      string
	ToolCount   int32
}
func (r *Reader) Agents(ctx context.Context, sources []string, after *page.KeyIDCursor, limit int) ([]AgentSummary, *page.KeyIDCursor, error)
func (r *Reader) McpServers(ctx context.Context, after *page.KeyIDCursor, limit int) ([]McpServerSummary, *page.KeyIDCursor, error)
```

The queries, in `internal/registry/queries.sql`:

```sql
-- name: ListAgents :many
-- Active agents and vendor agents, by key, then id, keyless last. externalId is
-- the subject of the earliest identity, by created_at, then id.
SELECT p.id, p.type, p.key, p.display_name, p.source, p.first_seen_at,
       i.subject AS external_id, o.id AS owner_id, o.type AS owner_type, o.display_name AS owner_display_name
FROM registry.principal p
LEFT JOIN LATERAL (
  SELECT subject FROM registry.principal_identity
  WHERE principal_id = p.id ORDER BY created_at, id LIMIT 1
) i ON true
LEFT JOIN registry.principal o ON o.id = p.owner_id
WHERE p.type IN ('agent', 'vendor_agent') AND p.status = 'active'
  AND (cardinality(@sources::text[]) = 0 OR p.source::text = ANY(@sources::text[]))
  AND (NOT @paged::boolean
       OR (sqlc.narg(after_key)::text IS NOT NULL
           AND (p.key > sqlc.narg(after_key) OR (p.key = sqlc.narg(after_key) AND p.id > @after_id) OR p.key IS NULL))
       OR (sqlc.narg(after_key)::text IS NULL AND p.key IS NULL AND p.id > @after_id))
ORDER BY p.key NULLS LAST, p.id
LIMIT @row_limit;

-- name: ListMcpServers :many
-- Active systems with at least one active tool that has a registry.tool row.
SELECT s.id, s.key, s.display_name, s.source, count(*)::int AS tool_count,
       o.id AS owner_id, o.type AS owner_type, o.display_name AS owner_display_name
FROM registry.resource s
JOIN registry.resource tr ON tr.system_id = s.id AND tr.type = 'tool' AND tr.status = 'active'
JOIN registry.tool t ON t.resource_id = tr.id
LEFT JOIN registry.principal o ON o.id = s.owner_id
WHERE s.type = 'system' AND s.status = 'active'
  AND <the same key-then-id paging as ListAgents>
GROUP BY s.id, o.id
ORDER BY s.key NULLS LAST, s.id
LIMIT @row_limit;
```

### `internal/api`

- **`agents.go`** holds `AgentsList` and `McpServersList`, shaped like `PoliciesList`: a cursor that doesn't parse is 400 `invalid-request` with `badCursor`, and the reader's rows map to the generated types with `optionalPrincipal` from `refs.go`.
- **`paging.go`** gains `keyIDPageArgs`, beside `keyPageArgs`.
- **`unbuilt.go`** loses `AgentsList` and `McpServersList`, and its comment names AURO-165 alone.
- **`roles.go`** doesn't change. The entries already name `readers`.

## Decisions

### 1. Only the two reads, and no contract change

The ticket was written in October as CRUD over four collections. The console reads two lists, and AURO-209 waits only on them. The registration fields need a migration and a contract change, and shared contracts land on `develop` first under their own ticket. So this plan serves AURO-208's shapes as they are, and AURO-209 can merge as soon as it's on `develop`.

### 2. A cursor of its own for keys that may be absent

Observed agents have no key, and the contract puts them last. `page.KeyCursor` holds only a key, so it can't say where in the keyless rows a page stopped. `KeyIDCursor` holds an optional key and the id. It has its own prefix, `kid:`, so a cursor from the policies list, or from a list ordered by time, is refused here, and one from here is refused there. That keeps the api-conventions rule that a cursor Auro didn't write for this list is refused.

### 3. `externalId` is the earliest identity

The contract says "the subject of its earliest identity". Earliest is `created_at`, then `id` for a tie, so the answer is stable when two identities arrive in one transaction.

### 4. Two sub PRs

The reader and cursor come first, so their tests run against Postgres without the handlers. The handlers and the stubs' removal follow. Each stays well under 600 lines, and the plan's own files don't count toward either.

## Data changes

None. No migration, no backfill, nothing to roll back in the database. `auro_registry` already has `SELECT` on every `registry` table.

## Test strategy

- **Locked** (`tests/acceptance/auro-16-registry-api/`): the scenarios not marked "(unit test)", sent through `api.NewHandler` against a testcontainers Postgres migrated and seeded with `demo/northwind/seed.sql` through `dbtest.Seed`, as `tests/acceptance/auro-64-demo-console/harness_test.go` does. Each scenario gets a database of its own, so a scenario can say "exactly" without another's rows getting in the way. The test inserts its own observed, retired and paging rows. The scenarios read the seed's keyed agents from the database rather than naming them all, so a ticket that seeds another agent doesn't break them.
- **Unit tests** (the implementer's): `KeyIDCursor`'s round trip and refusals; the readers before and after the change in `internal/api`; `TestEveryOperationHasARole`.
- **Walkthrough:** AURO-209's task 5.1, `/agents` on the seeded local stack showing Northwind's agents and the case system. It belongs to AURO-209, and runs once this is on `develop`.

## Non-functional requirements

- **Performance:** each list reads at most 201 rows. The lateral read of `principal_identity` has no index on `principal_id`, which is fine at the size of a client's agent list. If a page passes 100 ms at p95 on UAT, add the index under its own ticket.
- **Security:** no change to who can call them: a session, and `admin` or `auditor`. Default deny holds, because the role table already refuses every other role.
- **Privacy:** the fields are registry metadata, with no content (ADR-022). `externalId` is a client id, not a person. `PrincipalRef` names an owner by display name, as every other list already does.
- **Accessibility:** N/A, no UI.

## Rollout and rollback

Merges to `develop` through the final PR and reaches UAT with the next release. To roll back, revert the squash commit, and the stubs answer 503 again. AURO-209's screen already handles a 503 with its error row (AURO-209 design.md, decision 2).

## Observability

No new logs or metrics. A query error reaches the existing `api.failed` line with the request id, and the client gets a 500 Problem, as for every other list.

## Risks

- **[AURO-165 edits the same file and requirement]** → the second to merge rebases `unbuilt.go` and the `console-api` delta. Mitigation: both keep each other's lines, and `unbuilt.go` is deleted by whoever removes its last stub.
- **[AURO-212 seeds a fourth keyed agent, `claude`]** → a scenario that names exactly the seed's keyed agents, or pages on their count, would fail once both are on `develop`. Mitigation: the scenarios read the keyed agents and their count from the database, and check the three owners by key.
- **[Collation orders keys differently from what people expect]** → keys are lower-case kebab in the registry, so Postgres's default collation and byte order agree on them. The tests use the seeded keys.
- **[The 16 Dec call puts registration in this ticket]** → amend the plan by plan PR, with the migration and contract change in a sub PR that lands first.

## Stop and amend, specific to this plan

- Any change to `api/typespec/`.
- A migration, including an index.
- Any write to the registry.

## I'm not sure about

- **The registration fields' ticket.** Who opens the new ticket for owner, purpose and review date, and whether Kasun or I own it, once the 16 Dec call settles where agents are registered (task 0.2).

Settled on plan review:

- **The cursor.** `KeyIDCursor` stays its own type, as decision 2 has it, so the policies list's cursor doesn't change.
- **The clash with AURO-165.** Whoever merges second rebases `unbuilt.go` and the `console-api` delta, and whoever removes the last stub deletes the file.
- **`externalId`.** The earliest identity, by `created_at`, then `id`, as the contract words it. If the Found card shows people recognise a different id, that's a contract change for its own ticket.
