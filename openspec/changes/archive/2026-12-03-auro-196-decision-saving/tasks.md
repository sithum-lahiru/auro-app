# Tasks: AURO-196 show that a decision is saving

About 200 changed lines, so direct commits on the feature branch and one final PR.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR
- [ ] 0.2 Nabeel sees the new looks from a screenshot of a spike: the pending button on Approve and on Load more, and the read-only note while saving and after a 409. Check: his answer is on the plan PR, and any change to the look is in `deviations.md`
- [x] 0.3 Merge `develop`, which brings in AURO-192's `useMinute` (#501), and see whether AURO-191 has landed. Check: the console builds

## 1. The primitives (first)

- [x] 1.1 `Spinner`: `inline`. Check: its test finds `size-4` and `border-t-current` with `inline`, and today's classes without it
- [x] 1.2 `Button`: the spinner after the children, and `data-pending:cursor-wait`, when `isPending`. Check: the "a pending button" and "a pending press" tests pass, and "Load more while loading" passes in `LoadMoreTable.test.tsx`
- [x] 1.3 `TextArea`: `isReadOnly`, with its `read-only:` classes. Check: the "typing in a read-only field" test passes
- [x] 1.4 `DetailPanel`: `isCloseDisabled`. Check: the "Close held" and "Close by default" tests pass, and its other tests pass unchanged

## 2. The approval panel (second)

- [x] 2.1 `ApprovalDecideView`: `pendingChoice` in place of `isPending`, the pressed answer pending and the other disabled, and the note read-only while saving or stale. Check: it type-checks
- [x] 2.2 `ApprovalPanel`: pass `pendingChoice` and `isCloseDisabled`. Change `ApprovalPanel.test.tsx`'s "holds while a decision is in flight" and `ApprovalInboxSection.test.tsx`'s "holds the panel while a decision is in flight" to the new hold, and add a test for each "(unit test)" scenario in the `console` delta. Check: `make check` passes
- [x] 2.3 Check `make e2e`'s approve flow. Check: it passes unchanged

## 3. Close

- [x] 3.1 By hand on `make up`, in light and dark, with Slow 4G throttling: approve and deny by mouse and keyboard, a 409 from a second tab, Load more on Audit trail, and one VoiceOver pass. Check: before and after screenshots on the final PR
- [x] 3.2 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change
