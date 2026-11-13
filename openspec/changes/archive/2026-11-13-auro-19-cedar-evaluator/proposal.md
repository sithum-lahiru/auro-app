Tier: T2

# AURO-19: the Cedar evaluator (D-002)

Plane: AURO-19 (D-002). Author: Sabesan (`sabesan`). Reviewer: Thahsan, as tech lead.

## Problem

AURO-89 (PR #101) fixes what the Authorizer is asked and what it answers, but nothing decides yet. `cmd/authorizer` logs one line and exits. Every demo scene waits on a working evaluator. The hard date is Thu 19 Nov: AURO-73's model rule has moved into the Approved models pack with no Go check in the meantime, so scene 3's model rule bites only once this change's loader and packs are on `develop`. Only a final PR gets them there, and it runs every locked test, so this change is split (agreed on #141): it keeps what D-001 needs on `develop`, and AURO-107 takes `Preview`, scene 4 through MCP and the reload loop by Thu 26 Nov.

Who has it: the five callers of `Decide` (D-001's `ext_authz` adapter, AURO-25, AURO-73, HK-001, AURO-76), which test against `policytest.Fake` until this lands. Why now: Sprint 1 ends with the code freeze on Thu 26 Nov, and Demo 1 is Tue 1 Dec.

The Plane ticket asks for a Cedar model with groups and delegation, and conditions on purpose, data class, `hosting_region` and approval. `hosting_region` is AURO-89's `residency`. Each condition has a Northwind rule and a locked scenario here: purpose in `reads-only-for-a-held-purpose`, data class in the starter's forbids, residency in `pii-stays-in-canada`, approval in `case-writes-need-approval`, and a model's approval status in `model-approval`. Delegation is locked. Groups are unit tests only (design.md, "Test strategy"). The ticket's "20+ cases" is met by Northwind's cases and this plan's locked scenarios. The ticket covers only the model, so it's rewritten to this plan's scope: the loader, snapshot, holder and `-cases` too (draft 3, decision 1).

Tier T2: every `Decide` on the request path runs through this code.

## What this change owns

| Piece | Where |
|---|---|
| The loader: reads one applied ruleset from `registry` and refuses a bad one whole | `internal/registry` (queries and one exported function), `internal/policy` (the checks) |
| The snapshot: compiled policy sets, entities and lookups, immutable | `internal/policy` |
| The evaluator: names, labels, routes, the deciding set, gates, delegation, reasons | `internal/policy` |
| The holder: the current snapshot, with ADR-031's 24-hour limit | `internal/policy` |
| A case-file mode for the binary, `authorizer -cases <file>`, which the locked tests drive | `cmd/authorizer` |
| Northwind's packs in Cedar, and the seed's rules rewritten as Cedar | `packs/`, `demo/northwind/` |

## Non-goals

- **Serving.** No gRPC server, no `ext_authz`, no port. D-001 wires the evaluator into the running binary, rebuilds on a 5-minute timer until the reload loop lands, and adds the Authorizer to `coolify.yaml`.
- **`Preview`, scene 4 through MCP and the reload loop.** AURO-107, due Thu 26 Nov, with its own plan and locked tests.
- **The A-007 spike's 38 ported cases and the client-size benchmark.** AURO-108, in Sprint 2: regression tests the demo doesn't need.
- **Writing decision rows, inserting observed principals, opening approvals, consuming approval tokens.** D-001 and T-004. The evaluator takes "the token was consumed" as an input.
- **Apply.** R-003 writes the registry and sends `NOTIFY auro_apply`. Until it exists, the seed is the ruleset.
- **`auro test-policy`.** L-001, Sprint 2 (ADR-026). `-cases` is the seam it will reuse, not the command.
- **The scope index.** A separate Sprint 2 ticket. This change evaluates every policy.
- **Any change to AURO-89's contract, or any migration.** `delegated` in the Cedar schema is AURO-106's, on `develop`, not this change's.
- **Failure rules and `redact`.** As AURO-89.
- **`coverage` conditions.** `coverage` is the law-neutral replacement for `baa_covered` (ADR-009). The seed sets every resource's `coverage` to empty, and no Northwind rule reads it, because Northwind's demo needs none yet.

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | None changed. Reads `auro.authorizer.v1`, `internal/policy`'s types, `packs/auro.cedarschema` and `PolicyCaseFile`, all AURO-89's, and `delegated` once AURO-106 adds it |
| Modules | `internal/policy` (new files), `internal/registry` (new queries and `Ruleset`), `cmd/authorizer` (the `-cases` flag) |
| Tables | Read only: `registry.apply`, `principal`, `principal_identity`, `group`, `group_member`, `group_mapping`, `resource`, `model`, `tool` (read, though the seed has no tools until AURO-107), `model_approval`, `label_mapping`, `rule`, `policy`, `policy_rule`. No migration |
| Packs | New `packs/privacy-act-starter/` and `packs/approved-models/`, new `demo/northwind/northwind-access.cedar` |
| Seed | `demo/northwind/seed.sql`: Cedar source in every rule's `condition`, two new policies, `applicant-files` gets `case-system` and its purposes, `coverage` set, the case-writes rule gains approvers and expiry, and `vendor-agents-act-for-a-person` in the starter |
| Specs | `data-model`'s "A seeded laptop": `northwind-access` and its rules are `custom`, and that scenario becomes a unit test |
| Dependencies | None new. cedar-go v1.9.0 arrives with AURO-89 |
| Config and docs | The DAE `auro_authorizer_login` step in `docs/DEPLOYMENT.md` (the local login exists, from AURO-67), `cmd/authorizer/README.md`, `packs/README.md` rows for the two packs |
| Endpoints, jobs, flags | One flag, `-cases`. No endpoint or job |

Size: about 1,970 changed lines, excluding generated code, in four groups of under 600 (`tasks.md`). Most of it is tests and test data. AURO-107 is about 800 more, and AURO-108 about 530.

## Clashes with active plans

- **AURO-89** (Thahsan, PR #101, amended by #135, on `develop` since #138 on 10 Nov). This change builds on it as written, and `develop` is merged into the feature branch. #135 added `Preview` and "Scene 4 through MCP", which move to AURO-107. #101 took the two route asks on 9 Nov (483643b): on the hook and Connect a matching route denies as `forbidden`, naming the route rule, and the route test reads "a routed request is denied whenever the rules deny it on the target model". It merged without `labels` and group claims in the case format, so those are unit tests, and without `delegated`, which AURO-106 adds.
- **AURO-106** (`delegated` in the Cedar schema, decided on #141). One line in `packs/auro.cedarschema`, on `develop` under its own ticket, as shared schema lands there first. Group 3 doesn't wait for it, through the fallback in design.md, but the final PR does. T1 (#141): one additive line, set only by `Evaluate`, and this change's locked "with and without a person" scenario pins what it drives.
- **AURO-107** (Sabesan, `Preview`, scene 4 through MCP and the reload loop, due Thu 26 Nov). Split from this change on #141. It builds on `Holder`, `Resolve`, `Known` and `Evaluate`, and its plan is written alongside this one.
- **AURO-73** (Kishon, approved models). Its check is `model-approval` in the Approved models pack here, which carries AURO-73's status rule: only an `approved` model takes traffic, so `deprecated` stops it as `retired` does, with no Go check. Its `models.yaml` reaches `registry.model_approval` through R-003; until then the seed's approvals stand in.
- **AURO-76** (Piyal, PR #106, Connect). Connect passes labels unmapped, and this change maps them. AURO-76's three asks are answered in design.md, "Connect's reads for a person":
  - `no-pii-reads-by-vendor-agents` reads the request's data classes as well as the resource's
  - `cases.yaml` gains an unlabelled read of `applicant-files`
  - a staff read permit is written on data classes, as an allow-list of `public` and `internal`, so its walkthrough's unlabelled read is allowed

  Both changes edit `demo/northwind/seed.sql`: AURO-76 adds identities, label mappings and its `northwind-m365` rows. Whichever lands second rebases.
- **AURO-25** (Kishon, MCP routes). Tools resolve by connector and name through `registry.tool`. It calls `Decide` for a `tools/call` and `Preview` for a `tools/list`, and keeps a pending tool in the list unchanged. It tests against `policytest.Fake` until D-001 hands it AURO-107's `Previewer`, so its `tools/list` waits for AURO-107.
- **AURO-64** (Kishon, demo console). It reads seeded decision rows. Rule ids stay the same; only `condition` text and one rule's policy change.
- **Agent identity ADR** (D-003, draft). It decides which claims carry the agent and the person on the gateway. This change resolves whatever issuer and subject D-001 passes, so it doesn't depend on the answer. Scene 4 through MCP does, and that risk moves to AURO-107's plan.
- **D-001** (Thahsan, starting 10 Nov). It builds on `Holder`, `Resolve`, `Known` and `Evaluate`, so any change to them is sent to Thahsan. Until AURO-107's reload loop lands, it rebuilds the snapshot on a 5-minute timer.
