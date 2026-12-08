# Deviations: AURO-197 show Approve and Deny only to someone the approval asked

## Task 1.4: the fixtures need a future `expiresAt` too

- **Low.** Task 1.4 has each test that opens a pending approval in a panel set `canDecide`. Orval's mock also always gives `expiresAt` a past date, and the panel now hides the buttons once its clock passes `expiresAt` (decision 1). So those fixtures set an `expiresAt` an hour ahead as well: `ApprovalPanel.test.tsx`, `ApprovalInboxSection.test.tsx`, `PendingBannerSection.test.tsx`, `-approvals.test.tsx` and `-overview.test.tsx`. `e2e/approvals.spec.ts`'s scene 4 expired on 13 Nov 2026, so it moves to 2099, as `e2e/direct-loads.spec.ts` already has. Nothing outside the tests changes.

## Shape: two group PRs

- **Low.** `tasks.md` planned direct commits on the feature branch and one final PR. Groups 1 and 2 went up as a stack of two sub PRs into the feature branch instead, `-Panel` and `-Walkthrough`, so each is reviewed on its own. What they change is as planned.
