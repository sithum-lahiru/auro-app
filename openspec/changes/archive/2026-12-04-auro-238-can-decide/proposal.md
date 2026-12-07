Tier: T2

# AURO-238: canDecide and the approver group on ApprovalSummary

Plane: AURO-238, "Console API: canDecide on ApprovalSummary", split from AURO-197 as its contract ticket. Author: Kishon (`kishon`). Reviewer: the tech lead (`mthahzan`), who also writes the locked tests (ADR-008).

## Problem

The console shows Approve and Deny to anyone with the admin or approver role who opens a pending approval (`ApprovalPanel.tsx`, `canDecide`). The pool that can decide it is narrower. It holds the active people in the gate's `@approvers` group when the approval opened, less the actor and the person acted for (`InsertPool`). So Maya Chen, an admin outside Finance leads, sees the buttons on scene 4, selects Approve, and only then gets the 403 "Only someone this approval asked can decide it." So does anyone looking at their own request, or at one made on their behalf.

The console has nothing to check against. `ApprovalSummary` carries no pool and no answer, and `Me` carries only a display name and roles. The registry has the check, `IsApprover`, but it runs only when someone posts a decision. The group isn't stored either: `Open` uses `@approvers` to fill the pool and then drops it, so the console can't say who the approval is waiting for.

Who has it: every admin who opens a pending approval they weren't asked, and every requester who opens their own. On 8 Dec, a presenter signed in as Maya who selects Approve gets refused on stage.

Why now: AURO-197, the console's half, is due Fri 4 Dec for the 8 Dec cut, and it needs this field. Under CLAUDE.md a shared contract lands on `develop` first, under its own ticket.

Tier T2: it changes a contract (`ApprovalSummary`) and a schema (`approvals.approval`).

## What changes

- **`ApprovalSummary` gains `canDecide`**, required, worked out for the signed-in person. It's true only when the approval is pending, `expiresAt` is after now, and that person is an active person in its pool, by `IsApprover`'s rule. The list, the decision detail, and the approve and deny responses all fill it in.
- **`ApprovalSummary` gains `approverGroup`**, an optional `GroupRef`: the gate's `@approvers` group, with its key and display name, so AURO-197 can say "Waiting for someone in Finance leads".
- **`approvals.approval` gains `approver_group_id`**, nullable, set by `Open` from the gate's group key. Approvals opened before the migration have none, and their summaries carry no `approverGroup`.
- **One query per page.** `canDecide` is an `EXISTS` in `ListApprovals` and `GetApproval`, not one `IsApprover` call per row.
- **The API still refuses** anyone outside the pool. `canDecide` only tells the console what it can hide (AURO-132).

## Non-goals

- **The console.** The panel, the "Waiting for" line and walkthrough step 11 are AURO-197's.
- **Who is in a pool, or how it's built.** `InsertPool` is unchanged. Leaving an agent's owner out is AURO-131's.
- **A pool that follows the group.** The pool is still frozen when the approval opens (see design.md, "I'm not sure about").
- **Naming the people in the pool.** Only the group is named.
- **A principal id on `Me`.** It would rule out the actor and the person acted for, but not an admin outside the group. `canDecide` covers all three.
- **The Teams card, and the 409 "decided elsewhere" path.** Both are unchanged.
- **A backfill.** Older approvals keep a null group.

## Blast radius

- **Contract:** `api/typespec/console.tsp` gains `GroupRef`, and `ApprovalSummary` gains `canDecide` and `approverGroup`. Then `make generate`: `api/openapi/`, `api/jsonschema/`, `internal/api/generated`, the console's orval client and mocks, and `auro_models` under `python/models`. The Teams bot's approve and deny also answer an `ApprovalSummary` (`approvals.tsp`), so it receives both fields and reads neither.
- **Schema:** one migration adds `approver_group_id uuid REFERENCES registry."group"` to `approvals.approval`. It's null on existing rows, with no index and no backfill. `auro_authorizer`'s table-level `INSERT` grant covers it. `docs/data-model.md` lists it.
- **Go:** `internal/approvals` (`queries.sql` and sqlc output, `approvals.go`'s `Reader.List` and `Reader.Get` take a viewer, `open.go`, `decide.go`'s read-back) and `internal/api` (`approvals.go`, `decisions.go`).
- **Seed:** `demo/northwind/seed.sql` sets `approver_group_id` to Finance leads on the seeded approvals.
- **Fixtures:** console and Teams bot tests that build an `ApprovalSummary` gain `canDecide`, because the field is required. There's no behaviour change in either.
- **Endpoints:** none new. `GET /api/v1/approvals`, `GET /api/v1/decisions/{id}`, and both approvals' approve and deny answer the new fields. The Authorizer's request path changes only by one more column on the approval it inserts, in the same statement.
- **Jobs and flags:** none.
