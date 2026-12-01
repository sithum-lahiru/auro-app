# Deviations: AURO-189 primitive fixes

## A pointer opens a row when the press ends

- **Severity:** Low
- **Plan:** design.md, decision 3, says the cause of the mouse-open fault isn't pinned, and that task 1.2 fixes it in `DetailPanel` or `Table`.
- **What happened:** the Playwright check showed the cause. React Aria selects a row on `pointerdown`, the panel mounts and focuses its heading at once, and the browser then focuses the pressed cell on `mousedown`. React Aria's `Table` has no option to select on release, so `Table` holds a pointer's `onRowAction` until `pointerup`. A press that is cancelled, or taken over by a context menu or a native drag, opens nothing.
- **Effect:** a row opens on release, not on press. The release is heard anywhere on the page, so a press dragged off the row and let go still opens the pressed row, which a button wouldn't. Keyboard opening is unchanged. No spec scenario changes.

## Focus returned on close is ringed

- **Severity:** Medium
- **Plan:** the plan fixes focus when a panel opens. It says nothing about closing.
- **What happened:** checking the mouse open showed a fault that predates this change. After Escape, `DetailPanel` put focus back on the row, and the row had no ring, however it was opened. The panel returned focus while React was committing, and React drops a focus event fired then, so React Aria never learned the row had focus. `DetailPanel` still returns focus at once, so a keyed panel that replaces it finds the row as its opener, and just after the commit the row takes focus again if it still has it. It also finds its own section from the heading, because the section's ref isn't set when the heading first mounts.
- **Effect:** after Escape, the row that opened the panel has focus and its ring. A close by mouse leaves no ring, as before. `DetailPanel` was already in the blast radius, and no interface or scenario changes. It's Medium because the plan didn't ask for it: Piyal chose to fix it here on 30 Nov, and Thahsan sees it on the final PR.

## The change goes as two sub PRs

- **Severity:** Low
- **Plan:** tasks.md estimates about 250 changed lines, as direct commits and one final PR.
- **What happened:** the two fixes above and their tests brought the branch to 562 lines against `develop`, plan included, and archiving adds to that. A final PR with no sub PRs keeps the 600-line cap. Group 1 goes as `-Primitives` and group 2 as `-Screens`.
- **Effect:** the final PR has two sub PRs behind it. Nothing else changes.

## The row's ring is an outline

- **Severity:** Medium
- **Plan:** design.md, decision 2, draws the row's ring as Tailwind's `ring`, a box shadow. Its risks say that if a browser ignores a ring on a `tr`, each cell draws its part from `data-focus-visible-within-row`.
- **What happened:** task 3.1's pass on 1 Dec ran in Playwright's WebKit 27.2 as well as Chromium. WebKit computed the row's shadow and painted none of it, so a focused row showed only its bottom line in the focus colour. An outline on the row, set 2px inside it, painted in both, and a ring built from the cells did too. Piyal chose the outline, as the smaller change.
- **Effect:** the row's ring classes are `outline-*`, not `ring-*`. The delta's "focus on a cell" scenario names the outline class, and the row leaves "tabbing to the other interactive primitives" for a scenario of its own. The ring looks the same in Chromium. Real Safari 27.2 ran task 3.1's pass on 1 Dec, in light and dark, and paints the outline on Audit trail, Approvals and Evidence.

## What task 3.1 found in Audit trail's columns

- **Severity:** Low
- **Plan:** design.md, decision 5, adds `noWrap` and no column width, because no screen needs a width once Time and Result stay on one line.
- **What happened:** task 3.1's pass on 1 Dec showed two things decision 5 didn't expect. With a decision open at 1280, Time and the pill hold their line and the Rule column pays for it: it's about 100px wide, so the rule key breaks at its hyphens over four lines. Without the panel the Rule column is fine. The "Entry point" header wraps to two lines at 1280 and at 1440.
- **Effect:** nothing changes in this ticket. The plan makes no claim about either, and a column width is a plan amendment, not a deviation (design.md, "No column width").
