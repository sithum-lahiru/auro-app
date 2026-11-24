Tier: T2

# AURO-161: the console API contract for Overview, Policies and the approval tabs

Plane: AURO-161, "Console API contract: Overview, Policies, approval tabs and organisation name". Author: Thahsan (`mthahzan`). Reviewer: Thahsan, who also writes its locked tests, under an ADR-008 exception for AURO-161 that he decided on 24 Nov. The exception's line goes to `develop` in its own PR, [#408](https://github.com/Type-B-Digital/auro/pull/408) (tasks.md, 0.1), so the `approvals` check fails on the final PR, naming the plan PR.

## Problem

On 24 Nov the CEO asked for Demo 1's console to match the UI mockup, with an Overview screen and a Policies screen. The console has neither, and the Approvals screen shows only the pending inbox. The API has no operation for policies, no counts for the Overview's tiles, no way to list decided approvals in one call, and no organisation name for the sidebar and the Overview's subtitle.

Who has it: five tickets that build on this contract. AURO-162 (Sabesan) serves it, and AURO-39 (Overview), AURO-40 (Approvals' tabs) and AURO-42 (Policies) build the screens. Shared contracts land on `develop` first, under their own ticket (CLAUDE.md), so the console tickets can build against the generated mocks while AURO-162 builds the handlers. Why now: the freeze is Thu 26 Nov and the demo Tue 1 Dec, so this has to be on `develop` by Wed 25 Nov, midday.

Tier T2: it adds operations to the API contract.

## What changes

- **ADR-033 amends ADR-030.** It allows one summary operation to count, over at most 31 days, and allows `/summary` and `/deployment` as singletons beside `/me`. It also allows a plural filter, such as `statuses`, beside a singular one that `v1` already has. It's drafted in this plan PR, as ADR-032 was in AURO-28's.
- **`GET /api/v1/policies` and `GET /api/v1/policies/{key}`.** A page of policies, ordered by key, filtered by status: key, name, origin, version, base version, maps to, status, rule count, and the apply that last wrote it. The detail adds its rules in order: key, plain sentence, effect, action, Cedar source, and how many active policies hold each rule.
- **`GET /api/v1/summary`.** For a time range: decision counts (all, blocked, rerouted, flagged, pending). As of now: approvals waiting, AI in use (active apps, agents and vendor agents, less Auro's own Connect and Teams bot), and policy counts (active by origin, not applied, rules in use, rules shared). The console sends today's local midnight as `from`, so no time zone setting is needed.
- **`GET /api/v1/approvals` gains `statuses`.** It takes several values, for the Decided and All tabs. `status` keeps its single value, because `v1` only grows.
- **`status` loses its contract default.** Otherwise `validate` would write `status=pending` into every request with only `statuses`, and the refusal of the two together would refuse them all. The handler still falls back to pending, so what a caller sees doesn't change (design.md, decision 2).
- **`GET /api/v1/deployment`.** The organisation's display name, set per deployment, for the sidebar and the Overview's subtitle.
- **Until AURO-162 serves them,** the four new operations have closed role-table entries, as AURO-28 did, so every session gets 403 `no-role`. Their handlers answer 503 `unavailable`, though nothing reaches them over HTTP. `statuses` answers 503, because the approvals list is open. The roles AURO-162 opens are fixed here: `admin` and `auditor` for the policies and the summary, and anyone with a role for the deployment.

## Non-goals

- **The handlers, the SQL and the behaviour.** What each count means, ordering, defaults and range checks are written in the TypeSpec doc comments, and AURO-162 turns them into its own spec delta and tests (design.md, decision 1). The organisation name's environment value and its compose lines are AURO-162's too.
- **The screens.** AURO-38 to AURO-42 build them, against the generated MSW mocks until AURO-162 lands.
- **Configurable vendor names (AURO-164).** If it's green-lit by Wed morning, its fields join `Deployment` by a plan amendment, and AURO-164 drops to T1 (design.md, decision 4).
- **What the mockup shows with no data behind it:** what a policy applies to, who approved it, local changes, drafts, the evidence pack it feeds, the rule library (AURO-165), a rule's tests, and the change from yesterday, which the console gets by asking for yesterday's range.
- **A link into the Git host.** `ApplyRef.repo` is the name config gives the repository, such as `northwind/policy`, not a URL, so "Open in Git" has nothing to link to yet. A URL field can be added later, because `v1` grows.
- **Notifying the requester (AURO-163).**

## Blast radius

- **Decisions and rules:** `docs/adrs/adr-033-…md` and its line in `docs/adrs/README.md`, in the plan PR. `api/CLAUDE.md`'s rules, in group 1.
- **Contract:** `api/typespec/console.tsp`, then `make generate`: `api/openapi/openapi.yaml`, `api/jsonschema/`, `internal/api/generated`, the console's Orval client, models and MSW mocks under `console/src/shared/api`, and `auro_models` under `python/models`.
- **Go:** `internal/api/unbuilt.go` (new, four 503 stubs), `internal/api/roles.go` (four closed entries), `internal/api/approvals.go` (503 when `statuses` is sent), and their unit tests.
- **Endpoints:** four new, under `/api/v1/`, on the registry's public listener. One new query parameter on `GET /api/v1/approvals`.
- **No** migration, table, job, flag, environment value or console screen changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `console-api`: four operations and one query parameter in the contract, their access while unbuilt, and the metadata-only rule extended to the new shapes.

## Clashes with plans in flight

None of the plans `scripts/active-plans.sh` lists touches `console.tsp`, `roles.go`, `approvals.go` or the `console-api` spec. `AURO-64/kishon/DemoConsole-Seed` still shows, but AURO-64 was archived on 16 Nov, so the branch is stale.

Tickets with no plan yet that touch the same ground:

- **AURO-162** builds on this contract, and replaces `unbuilt.go` and the closed entries. The seed fix this plan asks of it (design.md, Risks) touches `demo/northwind/seed.sql`, which AURO-158 (Kishon, in flight) is rewriting. AURO-123 also lists any edit to that file as stop-and-amend, because UAT runs it.
- **AURO-163** (notify the requester) may change `approvals.tsp`, a different file, but the same `make generate` outputs. Whoever lands second regenerates.
- **AURO-164** would add its fields to `Deployment`.
