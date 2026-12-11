Tier: T2

# AURO-146: Client-neutral default packs, with AURO-21's routing and deny reasons

Plane: AURO-146, which owns this plan, and AURO-21 (D-004), which it closes. Author: Sabesan (`sabesan`). Reviewer: Thahsan, as tech lead.

## Problem

Auro's defaults in `packs/` are meant to suit any client, but three of their eight rules name Northwind's own things:

| Rule | Pack today | Names |
|---|---|---|
| `case-writes-need-approval` | `privacy-act-starter` | `system::"case-system"`, approvers `finance-leads` |
| `case-updates-need-approval` | `privacy-act-starter` | `tool::"case-system.update-case"`, approvers `finance-leads` |
| `pii-to-approved-model` | `approved-models` | `@route_to("model-y")` |

A second client that pins the starter gets gates on a system it doesn't have, approved by a group it doesn't have, and a route to a model it never registered. The CMHC run on UAT on Fri 18 Dec is the first time that matters. It also splits each Northwind gate from the grant it guards: `intake-agent-writes-cases` is in `northwind-access`, its gate in the starter.

AURO-21 (D-004) asks for pack rules that route `pii` to an approved Canadian model and deny a non-Canadian one with a reason. After AURO-74 the mechanics exist; what's missing is that the route lives in the client's repo, and the residency deny reaches every client that pins the defaults. Today `pii-stays-in-canada` names nothing of Northwind's but sits in `northwind-access`, so once the route leaves `approved-models`, a client on the defaults alone would have no residency check at all.

Why now: the sprint plan has both merged by Wed 16 Dec for the CMHC run on Fri 18 Dec.

Tier T2: the change alters the rules every request is decided by, and the seed.

## The change

- The three rules move, same keys and same Cedar, from `packs/rules/` to `demo/northwind/policy/rules/`, and into `northwind-access`. Their origin becomes `custom`.
- `pii-stays-in-canada` moves the other way, same key and same Cedar, from `demo/northwind/policy/rules/` to `packs/rules/` and into `approved-models`. Its origin becomes `auro_default`.
- `privacy-act-starter` keeps its four client-neutral rules; `approved-models` holds `model-approval` and `pii-stays-in-canada`. Both go to `0.2.0`; `northwind-access` goes to `0.2.0`.
- Northwind's `defaults.yaml` pins `0.2.0`. The seed follows: origins, `policy_rule` rows, versions, and the stored decisions and approvals that named the old policies.
- AURO-21: Northwind's route gives the routing reason, naming `northwind-access`. `pii-stays-in-canada` in `approved-models` gives the residency deny to every client that pins it, routed or not. A client with no route gets `model-approval`'s deny and reason for a model not approved for the class.
- Northwind's three case-tool grants name their tools, `search-cases` and `update-case`, in place of `resource in system::"case-system"`, so a tool added to the case system later stays closed until someone grants it (AURO-146 point 3). Keys stay. No decision in `cases.yaml` changes: `send-case-file` is still forbidden by `case-files-stay-in-the-agency`.
- The Northwind evidence pack is retitled and regenerated, since the starter no longer holds the gates it reports.

## Non-goals

- Whether the starter's personal-information and purpose rules should cover tool calls (AURO-146 point 4). MCP calls carry no data classes, so it needs its own design. A follow-up ticket, AURO-272.
- CMHC's own policy repo and gates. CMHC writes its own; this change only makes the defaults safe for it to pin.
- Any change to the evaluator, the loader, the registry schema or a contract.
- Keeping more than one version of a default in `packs/`. It ships one version per default until more than one client pins; a client pinned to `0.1.0` must upgrade with Auro. A follow-up once a second client pins.
- AURO-67's locked `seed_test.go:37-39`, which already fails on `develop` (every rule `auro_default`). This change makes three more rows fail it. A lock covers a whole file, retiring the whole file would drop its other checks, and the tooling can't reach an archived change, so it stays red and goes in `deviations.md`.

## Blast radius

- `packs/`, `demo/northwind/policy/`, `demo/northwind/seed.sql`, `demo/northwind/upgrade-0.2.0.sql` and `downgrade-0.1.0.sql` (new), `demo/northwind/evidence-pack.py`, `evidence/northwind/`.
- Unit tests that count rules per policy: `internal/policy/packs_test.go`, `internal/policy/scope_test.go`, `internal/registry/ruleset_test.go`, `internal/registry/reader_test.go`, `internal/db/db_test.go`.
- One locked test: `tests/acceptance/auro-74-shared-rules/scope_test.go`, "a route sees the requested model". The amended scenario is locked under this change, and AURO-74's old subtest is left failing and logged in `deviations.md`.
- Specs: `cedar-evaluator`, `console-api`, `policy-repo`.
- Docs: `packs/README.md`, `cmd/registry/README.md`, `python/intake-agent/tests/fixtures/05-update-pending.http`.
- DAE and UAT: a one-off upgrade script, `demo/northwind/upgrade-0.2.0.sql`, and its reverse, run in `psql` after the deploy. Each records its own apply and deletes nothing.

## Threat model

AURO-146 asks that points 2 to 4 reach AURO-4's threat model. Task 4.3 adds a note to AURO-4's `tasks.md`: a gate and its grant now share a policy, grants name their tools, and tool calls aren't checked for `pii` or purpose until point 4's follow-up.

## Clashes

- **AURO-149** (Kishon, plan PR #387): its tool-access delta quotes "…in the Privacy Act starter". The live reason becomes "…in northwind-access". Tell Kishon.
- **AURO-44** (Kasun): its design says a fresh registry can't pin Auro's defaults yet. This change helps; its specs that pin only the starter still hold.
- **AURO-148, AURO-254**: name the rules only, by key, which don't change. No clash.
