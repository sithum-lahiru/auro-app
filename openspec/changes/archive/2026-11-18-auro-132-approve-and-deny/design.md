# Design: AURO-132 Approve and Deny

## Interfaces

No TypeSpec or `.proto` change. The console calls the operations already in `api/typespec/console.tsp`:

```typespec
// Unchanged, from AURO-28
@route("{id}/approve") @post
approve(@path id: uuid, @body body: ApprovalDecision): ApprovalSummary | ProblemResponse;
@route("{id}/deny") @post
deny(@path id: uuid, @body body: ApprovalDecision): ApprovalSummary | ProblemResponse;
```

**Who sees the buttons.** The Actions column shows only on the pending list, and only when `useMeQuery()`'s roles include `admin` or `approver`. Auditors see no buttons. This hides the buttons and enforces nothing, because the API answers 403 `no-role` anyway.

**The dialog.** Approve or Deny opens a modal `Dialog` for that row, titled "Approve this request?" or "Deny this request?", that names who asked and what they asked to do. It has an optional Note `TextArea` with `maxLength` 500, the description "Up to 500 characters.", and a count on screen. Cancel closes it. Confirm calls the mutation with `{ note }`, or `{}` when the note is blank, and is disabled while the call is pending.

**On a refusal**, the dialog stays open, keeps the note, and shows the Problem's `title` through `problemOf`, in an `alert` role: 403 `not-an-approver` or `no-role`, 409 `already-decided` or `expired`, 404, 400. On a 401, the Section checks `isSessionEnded(error)` and the dialog shows `SessionEnded`, as `query-client.ts` leaves mutation 401s to their Section. A failure with no Problem shows "The decision didn't go through. Try again."

**The refresh.** The hook invalidates `getApprovalsListInfiniteQueryKey()`, `getDecisionsListInfiniteQueryKey()` and, when there's a `pendingDecisionId`, `getDecisionsGetQueryKey(pendingDecisionId)`. It does this on success, and on a 409 (`already-decided` or `expired`) or 404, because the row is stale then too. On success the dialog closes. On a 409 or 404 it stays open with the title, and the row has left the pending list by the time it closes. So if Teams decides first, Jordan reads the API's title, and the Approved list shows who decided. The dialog doesn't name the other channel.

**Focus after a success.** The refetch removes the row whose button opened the dialog, so focus moves to the next row's Approve, or the previous row's when it was the last. When the list empties, it moves to the empty state's "No pending approvals" title, which the Section renders and which takes `tabIndex={-1}`. On Cancel or a refusal, focus returns to the button that opened the dialog.

**Layout (ADR-016, ADR-017).** `Dialog` and `TextArea` go in `shared/components/ui/`, so screens never import `react-aria-components`. `hooks/use-decide-approval-mutation.ts` wraps both generated hooks. `views/DecideDialog.tsx` is presentational and holds no state, because Views hold none (`docs/REVIEWING.md`). `ApprovalInboxSection` holds the open row, the choice and the note's text, as local state. ADR-017 allows that for unsaved form text, and none of it belongs in a URL. The note is cleared when a different row or choice opens, and kept across a refusal.

## Test strategy

T1, so there are no locked tests.
- **Vitest**, run by `make check`: `Dialog` and `TextArea` (focus trap, Escape, label, count); `ApprovalTable` with and without the Actions column; `ApprovalInboxSection` over MSW, covering approve with no note, deny with a note, each refusal's title, the list refetched after success and after a 409, 401, the buttons for an admin-only and an approver-only `me`, the buttons hidden for an auditor-only `me`, the note cleared on another row, and focus after a success.
- **Playwright**, run by `make e2e`: a new `e2e/approvals.spec.ts`, added to the `smoke` project's `testMatch` in `playwright.config.ts`, which runs only the files it lists. With `page.route` stubs for `/api/v1/me`, the approvals list and the `approve` POST, as `direct-loads.spec.ts` does, an approver approves from `/approvals` and the row leaves.
- **Walkthrough** after `make up` and `make db-reset`. The seed has one approval, scene 4's (`demo/northwind/seed.sql`), and only Jordan is in its pool, so the order matters:
  1. Maya, as the admin, selects Approve on the seeded row and confirms. Pass: "Only someone this approval asked can decide it.", and the row stays pending.
  2. Priya, the auditor, sees the row with no buttons.
  3. Jordan approves it. Pass: it leaves the pending list, and `?status=approved` shows it decided by Jordan Blake.
  4. A second approval, from a second `make db-reset` or the gateway run's fresh one. Jordan denies it with a note, and `?status=denied` shows it.
  5. One keyboard-only pass: open, type a note, confirm, and check where focus lands.

  Then on UAT, with Entra: a fresh scene 4 approval, approved from the console. That's the check AURO-64 moved here.

  The UAT checks also go into `demo/northwind/WALKTHROUGH.md`, which UAT's dry run follows. In step 11, as the admin, Approve on the seeded row shows "Only someone this approval asked can decide it." and the row stays pending. In step 12, as Jordan, the seeded row has Approve and Deny. In "Pending, then approve", Jordan approves in Teams, or from `/approvals` if Teams isn't ready.

## Non-functional requirements

- **Security:** hiding only; the API enforces roles and the pool. The note goes only to the API, and the console never logs it.
- **Accessibility:** a modal from React Aria, with a focus trap and Escape. Focus moves as "Focus after a success" says. The refusal is in an `alert` role. The limit is read out with the label from the `TextArea`'s description, "Up to 500 characters.", and the count stays out of any live region, so it isn't read out on each keystroke.
- **Performance, privacy:** N/A beyond the above.

## Rollout and rollback

It ships with the registry image. Rolling back means reverting the PR, which leaves the inbox read-only and Teams as the only way to approve.

## Observability

Nothing new is logged. Each decision from the console already shows in the registry log as `approvals.decided` with the approval id, status, deciding principal and channel, and a refusal shows as the operation's 4xx. If the buttons are broken, the walkthrough shows no `approvals.decided` line after Confirm, and the row stays pending.

## Risks

- **An admin outside the pool sees the buttons.** Maya gets 403 `not-an-approver` on confirm. That's acceptable for the demo, since the dialog shows the reason, and a "can decide" field would be a contract change.
- **Teams isn't ready.** This change is then scene 4's only path, so the walkthrough runs on UAT before the 25 November freeze.

## I'm not sure about

- **The spec names AURO-125.** Settled: AURO-125 is closed on Plane as a duplicate of AURO-132, and its criterion "approve from console works" is in the spec delta. A delta can't change the spec's opening paragraph, so `tasks.md` edits `openspec/specs/console/spec.md`'s paragraph by hand at archive.
- **Teams and the console at once.** Settled in review: a 409 refreshes the list too (see "The refresh"), and the dialog doesn't name the other channel.
