# Tasks: AURO-189 primitive fixes

About 250 changed lines, so direct commits on the feature branch and one final PR.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR
- [x] 0.2 Merge `develop`, and see whether AURO-190 has landed. Check: the table views build

## 1. The primitives (first)

- [x] 1.1 `Chip`: `whitespace-nowrap`. Check: the "a long result" test passes
- [x] 1.2 Reproduce the mouse open in Playwright, then fix it in `DetailPanel` or `Table`. Check: the "open with the mouse" check fails before the fix and passes after, in `make e2e`
- [x] 1.3 `Table`: the ring on the row, none on the cell, with `focus-ring.test.tsx`'s cell case and `Table.test.tsx`'s "rings a focused cell" test changed to check the row. Check: the "focus on a cell" test passes, and a ring shows on the row in the browser
- [x] 1.4 `Button`, `Tabs`, `SegmentedControl`, `Select` and `Table`: the pointer. Check: the "an enabled control", "a disabled button" and "a read-only table" tests pass
- [x] 1.5 `TableColumn`: `noWrap`. Check: the "a column on one line" test passes

## 2. The screens (second)

- [x] 2.1 `DecisionTable`: Time on one line, the reason clamped to two. Check: its test finds `line-clamp-2` on the reason, and the reason's text is still in the row
- [x] 2.2 `RecentDecisions`: drop the chip wrapper, and set `noWrap` on Time and Rule in place of the cells' own `whitespace-nowrap`. Check: its tests pass, and the rule key is still on one line
- [x] 2.3 Approvals, Policies and Evidence at 1280: `noWrap` only on a column that still wraps. Check: by hand, in 3.1, and each column changed is named on the final PR

## 3. Close

- [x] 3.1 By hand on `make up`, at 1280 and 1440, in light and dark, with a keyboard pass that includes Evidence's table, and the row's ring in Safari as well as Chrome. Check: before and after screenshots on the final PR, and the not-allowed cursor on the disabled Export to SIEM
- [x] 3.2 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change
