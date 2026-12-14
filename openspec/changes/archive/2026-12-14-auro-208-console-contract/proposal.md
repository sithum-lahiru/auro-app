Tier: T2

# AURO-208: the console API contract for Rules, and Agents and MCP servers

Plane: AURO-208, "Console API contract: Rules, and Agents and MCP servers", with AURO-300 as its Plan sub-ticket. Author: Kishon (`kishon`). Reviewer: Thahsan, as tech lead.

## Problem

The Rules screen and the Agents and MCP servers screen are placeholders (AURO-213). Their data is hard-coded in `console/src/features/placeholders/constants/placeholder-rows.ts`. The API has no operation that lists rules, says which policies hold a rule, or lists the agents and MCP servers the registry knows. Rules appear only inside a policy's detail (`PolicyDetail.rules`) and as `RuleRef` on decisions and approvals.

Who has it: the tickets that build these screens and serve them. AURO-165 builds the Rules screen and AURO-209 the Agents screen. R-002 (AURO-16) serves the registry side. Shared contracts land on `develop` first, under their own ticket (CLAUDE.md), so the screens can build against the generated MSW mocks while the handlers are written. AURO-161 did the same for the Sprint 1 screens.

Why now: the sprint plan of 10 Dec has Kishon build the Agents screen and the Rules screen in Sprint 3 (Mon 4 to Thu 14 Jan), for the prospect demo on 18 or 19 Jan. Its "rest of Sprint 2" section asks for this contract before the break, so it has to be on `develop` by Fri 18 Dec.

Tier T2: it adds operations to the API contract.

## What changes

- **`GET /api/v1/rules` and `GET /api/v1/rules/{key}`.** A page of rules, ordered by key, filtered by origin, status and the policies that hold them. Each rule has its key, plain sentence, origin, effect, action, status, and the policies that hold it, with each policy's origin and status. The detail adds the Cedar source and the apply that last wrote the rule.
- **`GET /api/v1/agents`.** A page of the agents and vendor agents in the registry, ordered by key: type, key, name, the client id it was first seen by, owner, source and first seen. Filtered by `source`, so `source=observed` gives the agents Auro has seen that nobody declared: the screen's "Found, not registered" (design.md, decision 4).
- **`GET /api/v1/mcp-servers`.** A page of the systems a gateway route exposes as MCP tools, ordered by key: key, name, owner, source, and how many tools each has.
- **Until they're served,** the four operations answer 503 from stubs, as AURO-161's did. Their role-table entries open to `admin` and `auditor` from the start, because the `console-api` spec no longer allows a closed entry (design.md, `internal/api`).

## Non-goals

- **The handlers, the SQL and the behaviour.** Ordering, filters and what each field means are written in the TypeSpec doc comments. The tickets that serve the operations turn them into their own spec delta and tests (design.md, decision 1).
- **The screens.** AURO-165 and AURO-209 build them.
- **Usage per agent.** ADR-033 lets only `/summary` count, and the Metadata-only requirement refuses a field named `usage`. The Sprint 3 real-stats work adds it, and settles the ADR-033 question there.
- **Fields from Microsoft's inventory:** status (draft, published or quarantined), channels, generative or classic orchestration, and connectors. The registry has no columns or vocabulary for them, and ADR-009 keeps vendor detail out of core. The Sprint 3 ticket that imports the tenant's agents designs that schema, once AURO-295's tenant results are in, and extends this contract. `v1` only grows.
- **What the mock-up shows with no data behind it:**
  - an agent's model, what it can reach, and its review date
  - the team half of an owner, such as "Programs" in "Programs · M. Lopez", because `PrincipalRef` names the person only
  - a rule's number, its Who, Does, What and When, and its tests
  - "Open in Git", because `ApplyRef.repo` is a name, not a URL
- **Writes,** such as Register and Block.
- **AURO-207,** `ResourceRef`'s system. It changes the approvals handlers and the approval panel too, so it isn't contract-only, and nothing in these screens needs it (design.md, decision 6).

## Blast radius

- **Contract:** `api/typespec/console.tsp`, then `make generate`. That writes:
  - `api/openapi/openapi.yaml` and `api/jsonschema/`
  - `internal/api/generated`
  - the console's Orval client, models and MSW mocks under `console/src/shared/api`
  - `auro_models` under `python/models`
- **Go:**
  - `internal/api/unbuilt.go`, new, with four 503 stubs
  - `internal/api/roles.go`, with four entries for admin and auditor
  - their unit tests
- **Endpoints:** four new, under `/api/v1/`, on the registry's public listener.
- **No** migration, table, job, flag, environment value or console screen changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `console-api`:
  - four operations in the contract
  - their access while unbuilt
  - the Metadata-only rule extended to the new shapes

## Clashes with plans in flight

- **AURO-146 (Sabesan, client-neutral packs), final PR open.** It moves rules between `packs/` and Northwind's repo, and changes the seeded rule counts and origins. It doesn't touch `console.tsp`. The scenarios here are shape-only, so they name no seeded count. The serving ticket's tests should be written after AURO-146 merges.
- **AURO-212 (Piyal, Claude activity)** touches `internal/registry/ruleset_test.go`, not the contract. The sprint plan parks it.
- `scripts/active-plans.sh` lists many other branches whose final PRs have merged. Those branches are stale.
- **Tickets with no plan yet that touch the same ground:**
  - AURO-16 (R-002) serves the agents and MCP servers operations, and replaces their stubs.
  - AURO-165 and AURO-209 build the screens against the mocks.
  - AURO-207 also changes `console.tsp`. Whoever lands second reruns `make generate`.
