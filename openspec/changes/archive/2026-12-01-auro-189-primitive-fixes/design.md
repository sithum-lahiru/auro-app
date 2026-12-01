# Design: AURO-189 primitive fixes

## Interfaces

No contract change. One primitive's props grow:

```ts
// console/src/shared/components/ui/Table.tsx
export type TableColumn = {
  id: string;
  name: string;
  isRowHeader?: boolean;
  /** Keeps the header and every cell of the column on one line. */
  noWrap?: boolean;
};
```

## Decisions

1. **`Chip` never wraps.** `whitespace-nowrap` joins its base classes, and `RecentDecisions` drops its wrapper.
2. **The ring moves to the row, and cell focus stays.** The installed React Aria (1.22.1) has no row-only focus for `Table`: `focusMode` on a `Cell` only chooses between the cell and its child. So the cell keeps its focus and loses its own ring, and the row draws the ring when it or anything inside it has keyboard focus. React Aria marks the row for exactly that, with `data-focus-visible-within`, which a probe on 30 Nov showed set for both the row and a cell. Arrow keys still move between cells, which costs a keyboard user nothing they have today, though the ring no longer says which cell.
3. **A mouse open ends on the heading.** The cause isn't pinned yet. `DetailPanel` already focuses its heading when it mounts, so something gives focus back to the clicked cell afterwards. Task 1.2 reproduces it in Playwright first, then fixes it in `DetailPanel` or `Table`, whichever owns it. Escape needs no change of its own: with focus on the heading, the panel hears it.
4. **The pointer is a class on each primitive.** `cursor-pointer` replaces `cursor-default` on `Tab`, the segment, the `Select` option and the `Table` row, and joins `Button` and the `Select` trigger. A row gets it only when the table has `onRowAction`. `data-disabled:cursor-not-allowed` stays. Tailwind 4.3.5 writes it after `cursor-pointer` in the stylesheet, so it wins on a disabled control whatever the order in the class string. The by-hand pass checks it.
5. **A column can say not to wrap, and can't set a width yet.** `noWrap` adds `whitespace-nowrap` to the header and the cells. The ticket also asks for a width, but no screen here needs one once Time and Result stay on one line and the reason is clamped, and a primitive grows only when a screen needs it (`console/CLAUDE.md`). React Aria's own column widths need its `ResizableTableContainer`, so a width would be a class when its day comes.
6. **Column settings:** Audit trail's Time is `noWrap`, and its reason takes `line-clamp-2`, since the panel shows it in full. The Overview's Time and Rule columns use `noWrap` in place of their cells' own class, so the rule key stays on one line, as the mockup draws it, and so does its header. Result and Status columns need nothing: each is a `Chip`, which decision 1 keeps on one line. Approvals, Policies and Evidence change only if the by-hand pass finds a column that still wraps at 1280.

## Test strategy

T1, so there are no locked tests. Vitest covers each "(unit test)" scenario. The two tests that ring a focused cell today, `focus-ring.test.tsx`'s cell case and `Table.test.tsx`'s "rings a focused cell and column header like a row", change to check the row. Playwright adds one check on `/decisions`: click a row, the heading has focus, Escape closes the panel. `make check` and `make e2e` run them.

By hand on `make up`, at 1280 and 1440, in light and dark: the four faults on Audit trail, Approvals, Policies, Evidence and the Overview, and a keyboard pass through a table, including Evidence's, where a cell holds a link with its own ring.

## Non-functional requirements

- **Performance:** N/A.
- **Security:** N/A.
- **Accessibility:** the focus ring is still drawn for every keyboard focus in a table, on the row. Focus lands on the panel's heading after a mouse open, as it does after a keyboard open.
- **Privacy:** N/A.

## Rollout and rollback

Console only, embedded in the registry image. It reaches UAT in the cut Thahsan makes from `develop` after Thu 3 Dec. Rollback is reverting the commit.

## Observability

Nothing new is logged. The check within the hour is by hand after the UAT cut: on Audit trail, open a row with the mouse and press Escape, and see no wrapped pill and a pointer on the row.

## Risks

- **The row's ring is checked in Chromium only.** On 30 Nov a ring on a `tr` drew in a separate-borders table there. Task 3.1 checks Safari too, and Firefox isn't checked. If one ignores it, each cell draws its part of the row's ring from `data-focus-visible-within-row`, which React Aria already sets on every cell. That's a deviation and a change to the delta.
- **Decision 3 has no known cause yet.** If the fix needs more than `DetailPanel` or `Table`, it's a deviation.
- **AURO-190 edits the same cells,** and both are due Thu 3 Dec.

## I'm not sure about

Piyal's open points, with Thahsan's answers on #472 (30 Nov):

- **The ring on the row hides which cell has focus.** It's what the ticket asks for, but a keyboard user moving with the left and right arrows sees no change. Thahsan: go with the row. A cell holds only text, a screen reader still announces each cell, and Evidence's link keeps its own ring.
- **No column width.** The ticket asks for one, and this plan adds only `noWrap`, because no screen needs a width after it (decision 5). Thahsan: agreed. Adding one later changes `TableColumn`, so it's a plan amendment, not a deviation.
- **A narrower panel at 1280.** The ticket says it's worth trying. This plan leaves the panel at `w-96` and fixes the columns. Thahsan: keep `w-96`. Another width changes a layout the mockup draws.
