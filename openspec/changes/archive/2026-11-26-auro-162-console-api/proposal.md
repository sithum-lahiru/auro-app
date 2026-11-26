Tier: T1

# AURO-162: serve policies, the Overview's summary and the approval tabs

Plane: AURO-162, "Console API: serve policies, the overview summary and the approval tabs". Author: Sabesan. Reviewer: Thahsan, because it's a plan PR. Merged on `develop` by Thu 26 Nov, the code freeze.

## Problem

AURO-161 settled the shapes of four operations and one query parameter, and merged on `develop` as [#410](https://github.com/Type-B-Digital/auro/pull/410) (`39bfbec`) on 24 Nov, a day early, after its plan, [#409](https://github.com/Type-B-Digital/auro/pull/409). Until something serves them, the four operations answer 403 to everyone, and `statuses` on the approvals list answers 503. So Demo 1's Overview, Policies and Approvals screens (AURO-39, AURO-42, AURO-40) can only show mocks. This change serves them from the data that already exists, so the screens show real Northwind data.

AURO-161's locked tests cover only the shapes. What each operation answers is this ticket's to specify and test (#409's design.md, decision 1).

Tier T1, as the ticket sets it: read-only SQL on existing tables, handlers behind a role table, no contract, schema or request-path change, and the Authorizer is untouched. It goes to T2 if the reviewer wants the counts' meaning locked (design.md, "I'm not sure about").

## What changes

- **Policies.** `GET /api/v1/policies` and `GET /api/v1/policies/{key}`, read from `registry.policy`, `policy_rule`, `rule` and `apply`.
- **Summary.** `GET /api/v1/summary`: decision counts over `[from, to)`, approvals waiting, AI in use and policy counts.
- **Approval tabs.** `statuses` on the approvals list, and `status` with `statuses` refused.
- **Deployment.** `GET /api/v1/deployment`, with the organisation name from `AURO_ORGANISATION_NAME`, set in the DAE and UAT compose files.
- **Roles.** `admin` and `auditor` for the policies and the summary, and any session for the deployment.
- **Removals.** `internal/api/unbuilt.go`, the four closed role entries, `statuses`' 503, and AURO-161's three "before AURO-162 merges" scenarios (specs delta).
- **The seed.** The three Northwind policies point at the seeded apply, so `lastApply` is present. Only if Kishon and Kasun agree (tasks.md, 0.2).

## Non-goals

- **The contract.** AURO-161's. A shape change goes to its plan by amendment, and this plan follows it.
- **The screens** (AURO-39, AURO-40, AURO-42).
- **A migration, a new table, an index, a job or a flag.** `auro_registry` already reads `registry`, `decisions` and `approvals`.
- **Configurable vendor names (AURO-164)** and **notifying the requester (AURO-163).**
- **Laptop values.** `scripts/run-registry.sh` and `deploy/.env.example` don't get the organisation name, so a laptop's console shows none (design.md, "I'm not sure about").

## Blast radius

| Kind | Touched |
|---|---|
| Go areas | `internal/registry` (new `Reader`, queries), `internal/decisionlog` (`Counts`), `internal/approvals` (`List` takes several statuses, `CountPending`), `internal/page` (`KeyCursor`). `List`'s new signature changes its three calls in `internal/approvals/approvals_test.go`. No locked suite calls it: AURO-64's harness only builds the reader |
| Transport | `internal/api`: `policies.go`, `summary.go`, `deployment.go` (new), `approvals.go`, `roles.go`, `paging.go`, `server.go`. `unbuilt.go` deleted |
| Wiring and config | `cmd/registry/config.go`: the readers, and `AURO_ORGANISATION_NAME` |
| Deploy | `deploy/compose/coolify.yaml` and `coolify.uat.yaml`, one line each, which `scripts/check-coolify-files.sh` needs to match. UAT's is on AURO-123's stop-and-amend list |
| Seed | `demo/northwind/seed.sql`: one `UPDATE` after the apply row (tasks.md, 0.2) |
| Spec | `console-api`: added, modified and removed. `demo-environment`: one added requirement |
| Endpoints | The four AURO-161 adds, and `statuses` on `GET /api/v1/approvals` |
| Not touched | Migrations, `api/typespec`, generated files, the Authorizer, the hook, the gateway, the console |

## Clashes with plans in flight

`scripts/active-plans.sh` lists AURO-123, 148, 149, 158, 161, 25, 4, 64 and 7. None changes the Go files above, `coolify*.yaml` or the `console-api` spec, except AURO-161, which this builds on, and AURO-64's branch, which is stale (archived 16 Nov).

- **AURO-161.** This replaces its `unbuilt.go`, its four closed entries, its `statuses` guard and its unit tests for them. It must be on `develop` first, and its final PR syncs its delta into `openspec/specs/console-api/`, which this plan's MODIFIED blocks name. Whatever Thahsan changes in its doc comments before it merges is the meaning here (tasks.md, 1.0).
- **AURO-158** (Kishon) rewrites `demo/northwind/seed.sql`'s week, the Applicant helper's rows and the pack row (its proposal's blast radius). This change's one `UPDATE` sits by the apply row, a different block, but both edit the file.
- **AURO-123** (Kasun) lists "an edit to what UAT runs" as stop-and-amend: `coolify.uat.yaml` and `demo/northwind/seed.sql` are both named (its design.md:77 on `AURO-123/kasun/UatBringUp`). After an amendment there, such a fix goes to the frozen branch by PR, with a twin PR to `develop`. This change doesn't go that way: Thahsan picks its whole squash commit, after #410's, into the next UAT cut with the screens, and Kasun's acceptance reset on Fri 27 Nov applies the seed (#411). Kishon and Kasun still hear first, since both are working in those files (tasks.md, 0.2).
- **AURO-163** may change the approvals area. Whoever lands second merges `develop`.
