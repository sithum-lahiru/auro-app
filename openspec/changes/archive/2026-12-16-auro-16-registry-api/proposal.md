Tier: T2

# AURO-16: serve the agents and MCP servers

Plane: AURO-16, "R-002 · Registry CRUD API", with AURO-308 as its Plan sub-ticket. Author: Kishon (`kishon`), with Kasun. Reviewer: Thahsan (`mthahzan`), who locks the tests.

## Problem

AURO-208 put `GET /api/v1/agents` and `GET /api/v1/mcp-servers` on `develop` as a contract, and both answer 503 `unavailable` from stubs in `internal/api/unbuilt.go`. Its proposal names AURO-16 as the ticket that serves them.

Who has it: AURO-209, the Agents screen. It's built against the generated mocks, and its final PR waits until these operations are served on `develop` (AURO-209 design.md, decision 6). The 14 Jan insurer demo shows agents with their owners live, so the operations have to answer by then.

Why now: the proposed sprint plan to MVP of 14 Dec asks for this plan by Fri 18 Dec and its tests locked by Mon 4 Jan. The tests are locked as soon as the plan merges, so it can build before the break and AURO-209 can follow early in Sprint 3 (Mon 4 to Thu 14 Jan).

Tier T2: the two operations are new behaviour on the console API, and the plan changes a requirement of the `console-api` spec.

## What changes

- **`GET /api/v1/agents`** reads `registry.principal`: the active agents and vendor agents, ordered by key, then id, with keyless ones last. Each row has its earliest identity's subject as `externalId`, its owner as a `PrincipalRef`, its source and when Auro first saw it. `source` keeps only the sources it names.
- **`GET /api/v1/mcp-servers`** reads `registry.resource`: the active systems with at least one active tool that has a `registry.tool` row, ordered by key, then id, with keyless ones last. Each has its owner and `toolCount`.
- **A key-and-id cursor** in `internal/page`, because a key that may be absent can't order a page on its own (design.md, decision 2).
- **The stubs go.** `AgentsList` and `McpServersList` leave `unbuilt.go`. The rules stubs stay for AURO-165.

## Non-goals

- **The ticket's original scope.** R-002 asked for CRUD over principals, resources, models and tools. The console needs two reads, and AURO-208 left writes out. Writes come with the ticket that settles where agents are registered.
- **Registration fields: owner, purpose and review date.** They change the schema and the contract, and shared contracts land on `develop` first under their own ticket (CLAUDE.md). Where agents are registered, in the policy repo or in the console, is open question 1 of the sprint plan, so it goes to the 16 Dec call (design.md, "I'm not sure about").
- **Usage per agent, an agent's model, and fields from Microsoft's inventory.** AURO-208 leaves these to INV-2 and INV-1.
- **The rules operations.** AURO-165 serves them.
- **A contract change.** The shapes are AURO-208's, unchanged.

## Blast radius

- **Endpoints:** `GET /api/v1/agents` and `GET /api/v1/mcp-servers` stop answering 503 and answer 200 to `admin` and `auditor`. Who can call them doesn't change.
- **Go:** `internal/page` (a new cursor), `internal/registry` (`queries.sql`, `reader.go`, generated `internal/queries`), `internal/api` (a new `agents.go`, `unbuilt.go`, `paging.go`).
- **Tables:** reads of `registry.principal`, `registry.principal_identity`, `registry.resource` and `registry.tool`. No migration and no writes.
- **Spec:** `console-api`, the requirement "Who reads the rules, agents and MCP servers", plus two new requirements.
- **Jobs and flags:** none.
- **Console:** none. AURO-209's screen starts showing real data once both are on `develop`.
