# Tasks: AURO-40 the Approvals screen

Each group is one sub PR, estimated under 600 changed lines. The largest part is moving the dialog's test cases into the panel's in groups 3 and 4.

## 0. Before code

- [x] 0.1 The plan's reviewer confirms T1, the panel's place, and whether the final PR waits for group 5. Thahsan answered on #420 on 25 Nov. T1 is confirmed. The panel goes in `shared/components/domain/`, as the first Section in `shared/`. The final PR waits for group 5, and group 5 waits for AURO-162's `statuses` on `develop`. If AURO-162's tabs miss Friday, the final PR goes without group 5, and "The approval tabs" moves out of this change into a follow-up, with a deviation
- [x] 0.2 Code starts on top of AURO-38. Once it's on `develop`, merge `develop` into `AURO-40/kasun/ApprovalsScreen`. To start sooner, merge `AURO-38/kishon/ConsoleShell` once its sub PR 2 has merged into it, after telling Thahsan. Check: the feature branch has AURO-38's `PageHeader`, its restyled `DetailPanel`, and its `getGetSummaryQueryKey()` in `use-decide-approval-mutation.ts` before 1.2 starts

## 1. The table and the selection (sub PR 1)

- [x] 1.1 Waiting's and the expiry line's rounding in `shared/utils/format.ts`. `labels.ts`, `asked.ts` and `approval-types.ts` move to `shared/constants/approval-labels.ts`, `shared/utils/asked.ts` and `shared/services/approval-types.ts`, and pending reads "Needs approval". Check: the format unit tests, with a fixed clock, and `biome ci` passes with no `shared/api` import outside `services` and `hooks`
- [x] 1.2 `ApprovalTable`: Who, Request, Status and Waiting, with selectable rows and the open one marked, on AURO-38's `Table` and `Chip` as they are. Check: "the table's columns"
- [x] 1.3 `?approval=` in `search-params.ts` and the route. Opening a row adds a history entry and closing adds another, as on `/decisions`. `ApprovalsScreen` passes it and its callbacks to `ApprovalInboxSection`, which marks the selected row. Check: "Back closes the panel", `search-params.test.ts` and `-approvals.test.tsx`

## 2. The panel, read only (sub PR 2)

- [x] 2.1 `shared/components/domain/ApprovalPanel` and `ApprovalPanelView`, with the props in design.md's Interfaces and no deciding yet. `ApprovalInboxSection` finds `?approval=` among its rows, keeps that copy until the selection changes, and renders the panel beside the table, or the not-found state for an id it never found (design.md, decision 5). Check: "scene 4 in the panel", "a decided approval", "a shared approval link" and "an approval not in the list"
- [x] 2.2 `shared/hooks/use-identification-query.ts`, and the identity line in the panel. Check: "an admin sees the identity check" and "an approver sees no identity check"
- [x] 2.3 The panel's props for AURO-39. Check: Kishon has them on AURO-39, as a comment Claude drafts and Kasun posts

## 3. Deciding in the panel (sub PR 3)

- [x] 3.1 `use-decide-approval-mutation.ts` moves to `shared/hooks/` with its `refresh`, including AURO-38's `getGetSummaryQueryKey()`. `ApprovalPanel` takes the note, the mutation, and the problem and session-ended states, and calls `onDecided`. Check: "the row leaves the list with the panel open", and each "Approvals inbox" scenario as a Vitest case. Until group 5, the Decided tab's part of "Jordan approves scene 4's approval", "Jordan denies, with a note" and "no buttons on other statuses" is checked through `?status=approved` and `?status=denied`. AURO-38's "the count after a decision" unit test passes
- [x] 3.2 Focus after a decision, in `ApprovalInboxSection`: the row at the decided row's index, then the last row, then the empty state's title. The close after a decision replaces the history entry (design.md, decision 9). Check: "focus after a decision" and "Back after a decision"

## 4. The dialog goes (sub PR 4)

- [x] 4.1 The rows' Approve and Deny, `DecideDialog`, and their cases in `ApprovalInboxSection.test.tsx` and `ApprovalTable.test.tsx` go. Check: `make check`, and AURO-38's "the count after a decision" unit test passes, deciding through the panel if it drove the dialog
- [x] 4.2 `e2e/approvals.spec.ts` approves scene 4 from the panel. Check: `make e2e`
- [x] 4.3 `WALKTHROUGH.md`: steps 11 and 12 select the seeded row and use Approve in its panel, and step 15 has Priya select the seeded row and check that its panel has no note and no buttons. Check: each step reads right against the screen on `make up`

## 5. The tabs (sub PR 5)

- [x] 5.1 Before any of group 5: AURO-162's `statuses` is on `develop`, and `develop` is merged into the feature branch. Check: on `make up`, signed in, `/api/v1/approvals?statuses=approved` answers 200, not 503, from the browser. A request with no session answers 401 either way
- [x] 5.2 `ui/Tabs`, `TabList`, `Tab` and `TabPanel` on React Aria's, exported from `ui/index.ts`. Check: the `console-primitives` "arrow keys", "controlled" and "a tab names its panel" scenarios
- [x] 5.3 `?tab=` replaces `?status=` in `search-params.ts` and the route, and a tab change drops `?approval=`. `ApprovalStatusFilter` goes. `ApprovalsScreen` wraps the page header and the inbox in `Tabs`. Check: "an old status link", "a bad tab" and "a tab change closes the panel", and `search-params.test.ts`
- [x] 5.4 `use-approvals-list-query.ts` takes the tab: pending at `limit=200` for Waiting, `statuses` for the others. `ApprovalTabsSection` reads the pending page and renders `ApprovalTabs` with the count. Each tab's empty state (design.md, decision 4). Check: "the Waiting count", "more than 200 waiting", "the Decided tab", "the All tab", "a tab the API can't serve yet" and "an empty tab", and the Decided tab's part of "Jordan approves scene 4's approval", "Jordan denies, with a note" and "no buttons on other statuses", moved off `?status=`
- [x] 5.5 `e2e/direct-loads.spec.ts`: `?tab=decided`, `?approval=<id>`, a bad tab and an old `?status=`. Its pending approval's action becomes `call`, as scene 4 has it. Check: `make e2e`
- [x] 5.6 `WALKTHROUGH.md`'s Proof beat reads "the Decided tab" in place of "`/approvals` filtered to Approved". Check: it reads right against the screen on `make up`

## 6. Close

- [x] 6.1 By hand, once AURO-158 is on `develop`, on `make up` after `make db-reset`: walkthrough steps 11, 12 and 15, and the Proof beat, as Maya, Jordan and Priya, in light and dark beside the mockup's screen 02, and once with the keyboard only. Request reads the seed's tool name, "Call Update a case", there. Check: screenshots on the final PR
- [x] 6.2 `make check` and `make e2e`, then `/self-review` and the final PR into `develop`. That PR archives this change. OpenSpec ignores a delta's Purpose, so the archive rewords the `console` spec's Purpose by hand, as AURO-132 did, from "an inbox by status where an admin or approver can approve or deny" to the tabs and the panel. AURO-38's task 3.2 rewords the same paragraph, so whoever archives second merges the two. Check: the Purpose names the tabs and the panel, and keeps AURO-38's wording if it's there
