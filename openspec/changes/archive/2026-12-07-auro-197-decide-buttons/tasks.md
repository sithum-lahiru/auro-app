# Tasks: AURO-197 show Approve and Deny only to someone the approval asked

About 150 changed lines, so direct commits on `AURO-197/kishon/DecideButtons` and one final PR.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR
- [x] 0.2 AURO-238's final PR has merged into `develop`. Merge `develop` into the feature branch, then `make generate`. Check: `console/src/shared/api/model/approvalSummary.ts` has `canDecide` and `approverGroup`, and `make check` passes

## 1. The panel

- [x] 1.1 `ApprovalPanelView`'s Approver row. Check: the row's scenarios in "The approval panel's approver" pass
- [x] 1.2 `ApprovalPanel` shows the buttons on a deciding role, `canDecide` and the clock, and keeps them while a decision saves (design.md, decisions 1 and 4). Check: the delta's "(unit test)" scenarios for the buttons pass
- [x] 1.3 `ApprovalPanelView`'s expired box. Check: "A pending approval past its expiry" passes
- [x] 1.4 Every test that opens a pending approval in a panel sets `canDecide`, and `approverGroup` where it checks the Approver row, rather than taking the mock's random value. Check: no such test builds its approval without `canDecide`, and `make check` and `make e2e` pass

## 2. The walkthrough

- [x] 2.1 `WALKTHROUGH.md` step 11's new pass mark, with design.md decision 5's `fetch` as written there, and step 15's Approver row. Check: each step reads as the delta says, and step 11's pass mark is `403 not-an-approver`

## 3. Close

- [x] 3.1 By hand on `make up`: Jordan, Maya and Priya on scene 4, and one approval past its expiry. Check: screenshots on the final PR
- [x] 3.2 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change
- [ ] 3.3 Once it's on UAT, run steps 11, 12 and 15. Record the result on AURO-197
