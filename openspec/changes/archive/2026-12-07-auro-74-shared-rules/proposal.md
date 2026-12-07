Tier: T2

# AURO-74: Policies as sets of shared rules (PL-001)

Plane: AURO-74 (PL-001). Author: Sabesan (`sabesan`). Reviewer: Thahsan, as tech lead, who also takes the Authorizer side.

## Problem

A policy today is one Cedar file, and each rule in it belongs to that file alone. The registry already allows more: `registry.policy_rule` links many policies to many rules, and `registry.policy_scope` gives each policy a scope. Neither reaches a decision:

- `policy.Build` refuses a rule held by two active policies ("repeats @id"), and `RulesetRules` returns such a rule twice. So `rulesShared` on the Policies screen is always 0.
- The evaluator ignores `policy_scope`. The starter is scoped to agents and vendor agents in the seed, and each of its rules has to say so again itself.
- A `Match` names one policy, the rule's only one.
- Nothing shows which policies a rule change touches. A compliance officer reviewing a pack PR sees a Cedar diff, not the policies it changes. AURO-227 builds that listing, after this change.

PL-001 asks for a policy repo split into `rules/` and `policies/`, where a policy is rule references plus a scope and a version (plus `base_version` for a copy of an Auro default). The Authorizer evaluates every active policy whose scope matches, the stricter result wins, a decision names its rule and policy, and CI lists every policy a shared-rule change affects.

Who has it: Kasun's L-001 (AURO-44, `test-policy` and apply) and D-005 (AURO-22) build on this layout, then AURO-165 (Rules screen, "used in n policies") and the CMHC run on UAT on Fri 18 Dec. Why now: L-001 can't start until this merges, which the sprint plan puts at Fri 11 Dec.

Tier T2: the snapshot build and the evaluator are on every request's path.

## Order

The ticket lists "Depends on: D-004". The sprint plan runs this first, with D-004 (AURO-21) writing its pack rules in the new layout afterwards, and Sabesan owns both. This plan follows the sprint plan. Plane's dependency is reversed in task 0.2.

## What this change owns

| Piece | Where |
|---|---|
| The policy repo layout: `rules/<key>.cedar`, one rule each, and `policies/<key>.yaml` | `packs/` (Auro defaults), `demo/northwind/policy/` (the demo client's repo) |
| The file contracts, `PolicyFile` and `DefaultsFile`, on `develop` first under AURO-223 | `api/typespec/policy-files.tsp`, generated `api/jsonschema/` |
| The repo loader: reads Auro's defaults and client repos into rules (with apply's fields and content hash) and policies (with their pinned status), and refuses a bad repo whole | New `internal/policy/repo`; `packs/packs.go` embeds `rules/` and `policies/` |
| A rule held by several policies, and each policy's scope, in the snapshot | `internal/policy` (`Source`, `Build`), `internal/registry` (`RulesetRules`, new `RulesetScopes`) |
| Scope on the request path, and a `Match` per policy holding the matched rule | `internal/policy` (`Evaluate`, `Preview`) |
| The pack README, and ADR-029's "one file per pack" | `packs/README.md`, a new ADR |

## Non-goals

- **The policy version in the decision log.** The ticket says a decision records the policy version. That's a decision-log column, and maybe a proto field, so it's a shared contract and lands on `develop` first under its own ticket (task 0.1). This change keeps each policy's version in the snapshot so that ticket only has to write it. `registry.policy` keeps only the current version, so that ticket blocks L-001's apply (AURO-44) in Plane: no version changes before decisions record it.
- **The CI listing of policies a rule change touches** (`auro policy diff` and a job summary). Split into its own ticket, AURO-227 (task 0.7), so AURO-74 merges by 11 Dec without it and L-001 can start. It builds on `repo.Load` and `repo.Hash`.
- **Apply.** Nothing writes the registry from the repo yet except `demo/northwind/seed.sql`. L-001 builds apply on this loader. The seed stays hand-copied, and a unit test keeps it equal to the repo.
- **Changing the demo's decisions.** Every case in `demo/northwind/cases.yaml` decides as before (see design.md, "The starter's scope").
- **The Rules screen** (AURO-165) and any console change.
- **Client-neutral packs** (AURO-146) and pack routing and deny reasons (AURO-21). Both write rules in this layout after it lands.

## Blast radius

- Contract: new `AuroFiles.PolicyFile` and `DefaultsFile` and their JSON Schemas, landed on `develop` first (AURO-223).
- Go: `internal/policy` (`source.go`, `build.go`, `evaluate.go`, `preview.go`, `packs_test.go`), new `internal/policy/repo`, `internal/registry` (`queries.sql`, `ruleset.go`, `northwind_test.go`), `cmd/auro`.
- Packs: `packs/privacy-act-starter/` and `packs/approved-models/` move to `packs/rules/` and `packs/policies/`; `demo/northwind/northwind-access.cedar` moves to `demo/northwind/policy/`, which gains `defaults.yaml` pinning both defaults. `packs/packs.go` embeds the new folders.
- Seed: none of `demo/northwind/seed.sql`'s rows change. Its comments name the new paths.
- Tables: none changed. `registry.policy_scope` is read for the first time, by the Authorizer's existing grant.
- Endpoints, jobs and flags: none.
