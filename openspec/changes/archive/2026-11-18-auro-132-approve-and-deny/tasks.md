# Tasks: AURO-132 Approve and Deny

Two groups, each under 600 changed lines, as stacked sub PRs into `AURO-132/kishon/Approve-And-Deny`: the primitives first, so they're reviewed on their own, then the inbox.

## 1. Primitives (`AURO-132/kishon/Approve-And-Deny-Primitives`)

- [x] `shared/components/ui/`: `Dialog` and `TextArea` primitives, exported from `index.ts`. `TextArea` takes a description and shows a count outside any live region
- [x] `EmptyState`: a way to take focus
- [x] Tests: focus trap, Escape and focus return for `Dialog`; label, description, `maxLength` and count for `TextArea`
- [x] `make check` passes

## 2. Inbox (`AURO-132/kishon/Approve-And-Deny-Inbox`)

- [x] `hooks/use-decide-approval-mutation.ts`: approve or deny, invalidating the approvals list, decisions list and the pending decision on success, 409 and 404
- [x] `views/DecideDialog.tsx`, holding no state: title, who asked, note with description and count, Problem title in an alert, Cancel and Confirm
- [x] `ApprovalTable`: an Actions column when the Section passes `onDecide`
- [x] `ApprovalInboxSection`: pass `onDecide` only for pending and `admin` or `approver`. Hold the open row, choice and note, clearing the note on another row or choice. Move focus after a success
- [x] Vitest over MSW for each scenario in the spec delta, and `make check` passes
- [x] `e2e/approvals.spec.ts`, added to the `smoke` project's `testMatch`, approving over `page.route` stubs, run with `make e2e`
- [x] `demo/northwind/WALKTHROUGH.md`: steps 11 and 12, and "Pending, then approve", as `design.md` says

## 3. Check and close

- [x] The walkthrough in `design.md`, locally in its order, with the result and the `approvals.decided` lines on the final PR
- [ ] The walkthrough's UAT half, after this merges, on the first frozen branch (see `deviations.md`)
- [x] At archive: edit `openspec/specs/console/spec.md`'s opening paragraph by hand, so `/approvals` is no longer "a read-only inbox" and Approve and Deny no longer "come with AURO-125"
