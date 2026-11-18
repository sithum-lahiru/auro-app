Tier: T1

# AURO-132: Approve and Deny in the console's approvals inbox

Plane: AURO-132. Author: Kishon (`kishon`). From AURO-28's design decision 7, moved out of AURO-64.

## Problem

`/approvals` is read-only. AURO-28 put `POST /api/v1/approvals/{id}/approve` and `/deny` on `develop` (#326), with generated `useApprovalsApprove` and `useApprovalsDeny` hooks, but nothing in the console calls them. If Teams isn't ready for the 1 December demo, these buttons are scene 4's only way for Jordan to approve. It has to land by Wed 25 November, before the freeze.

Tier T1: console only, over operations already on `develop`. There's no contract, schema or request-path change, and no new dependency. The `console` spec's two "no Approve or Deny buttons" scenarios change, so the plan carries a delta for them.

## Non-goals

- Any API change. The API stays the source of truth on who may decide, and the console only hides buttons.
- Showing the buttons only to people in the approval's pool. The list has no field for that (see Risks in `design.md`).
- Approve and Deny from `/decisions`' detail panel.
- Bulk decisions, and showing a decided approval's note.

## Blast radius

| Kind | Touched |
|---|---|
| Console | `shared/components/ui/`: new `Dialog` and `TextArea` primitives, on `react-aria-components`, with tests |
| Console | `features/approvals/`: a decide hook, a `DecideDialog` View, an Actions column in `ApprovalTable` for pending rows, and wiring in `ApprovalInboxSection` |
| Console | `e2e/approvals.spec.ts`, approving over stubbed routes, and its entry in `playwright.config.ts`'s `smoke` project |
| Console | `shared/components/layout/EmptyState`: a way to take focus, for the list emptying after a decision |
| Specs | `console`: the Approvals inbox requirement, modified, and the spec's opening paragraph edited by hand at archive, because a delta can't change it |
| Docs | `demo/northwind/WALKTHROUGH.md`: steps 11 and 12, and the script's "Pending, then approve" beat |
| Modules, tables, endpoints, jobs, flags | None |

Clashes: none. No active plan touches `console/src/features/approvals`. AURO-29's Teams bot decides the same approvals through other operations, and the API settles a race with 409 `already-decided`.
