Tier: T1

# AURO-197: Show Approve and Deny only to someone the approval asked

Plane: AURO-197. Author: Kishon (`kishon`). Its contract half is AURO-238, which adds `canDecide` and `approverGroup` to `ApprovalSummary`.

## Problem

The approval panel shows the note, "Deny with reason" and Approve to any session with the admin or approver role, on any pending approval (`ApprovalPanel.tsx:46-47`). The pool that can decide it is narrower: the active people in the gate's approver group, less the actor and the person acted for. So Maya Chen, an admin outside Finance leads, sees the buttons on scene 4, selects Approve, and only then gets the 403 "Only someone this approval asked can decide it." So does anyone who opens their own request, or one made for them. On 8 Dec, a presenter signed in as Maya who selects Approve is refused on stage.

Nobody who can't decide is told who can. And a row can stay pending for up to one notifier tick after `expiresAt`, when the panel says "Past its expiry" and then "If nobody decides by then, it expires".

Tier T1: console and walkthrough only. AURO-238 carries the contract and the registry, and this change only reads them.

## What changes

- **The panel follows `canDecide` and the roles.** The note and both buttons show only when the session has the `admin` or `approver` role, `approval.canDecide` is true, and `expiresAt` hasn't passed by the panel's clock. Both decide it, because the API checks the role before the pool.
- **An Approver row says who decides.** The panel's list gains the mockup's Approver row, reading "Finance leads", from `approverGroup`'s display name, or its key without one. Everyone sees it, approvers included. With no `approverGroup`, as on an approval opened before AURO-238, the row is left out.
- **A pending approval past its expiry reads as expired.** The panel's expiry box reads "Expired" with the time, and "Nobody can decide it now. The next try opens a new approval." There are no buttons, unless a decision is already saving. The status chip and the table keep "Needs approval" until the notifier's next tick.
- **Walkthrough step 11** changes its pass mark: Maya's panel on scene 4 has no buttons and its Approver reads Finance leads, and a `fetch` to its `approve` from the same window answers 403 `not-an-approver`. Step 15 adds the Approver row to Priya's panel.
- **The API still refuses** anyone outside the pool. The console only hides (AURO-132).

## Non-goals

- Anything in the API, the contract or the pool. That's AURO-238, and `InsertPool` is unchanged.
- Naming the people in the pool. Only the group is named (AURO-238, decision 5).
- Showing a pending row past its expiry as Expired in the chip or the table. The status is the registry's, until the notifier's tick.
- The Teams card, and the 409 "decided elsewhere" path.

## Blast radius

| Kind | Touched |
|---|---|
| Views | `ApprovalPanel` (reads `canDecide` beside the roles), `ApprovalPanelView` (the Approver row and the expired box) |
| Tests | Every test that opens a pending approval in a panel sets `canDecide` itself, and `approverGroup` where it checks the Approver row, since Orval's mocks pick `canDecide` at random: `ApprovalPanel.test.tsx`, `ApprovalInboxSection.test.tsx`, `PendingBannerSection.test.tsx`, `routes/-approvals.test.tsx` and `routes/-overview.test.tsx`. `e2e/approvals.spec.ts`'s scene 4 changes from AURO-238's `false` to `true` |
| Specs | `console`: "Approvals inbox" modified, and "The approval panel's approver" and "A pending approval past its expiry" added |
| Docs | `demo/northwind/WALKTHROUGH.md`, steps 11 and 15 |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:

- **AURO-238** (Kishon) has to reach `develop` first, with #540 and its amendment #542 still open. The plan can merge before then, and the code waits (tasks.md, 0.2).
- **AURO-191** (Piyal) is Done in Plane, with branches still on the remote. It changed the console fixtures that AURO-238 then edited. Task 0.2's merge of `develop` shows whether anything is left.
- No other plan in flight touches `ApprovalPanel` or step 11.
