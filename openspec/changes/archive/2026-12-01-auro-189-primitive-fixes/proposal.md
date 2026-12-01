Tier: T1

# AURO-189: Fix pills, the pointer, row focus and table widths

Plane: AURO-189. Author: Piyal (`piyal`). Found in Thahsan's console audit on 30 Nov, on `develop` at `dd941a13`.

## Problem

Four faults in the shared primitives show on every screen, and the next demo is Tue 8 Dec. Thahsan cuts the next UAT version from `develop` on Thu 3 Dec.

1. **Pills wrap.** `Chip` has no `whitespace-nowrap`, so "Sent for approval" breaks onto two lines in Audit trail. The Overview hides it with its own wrapper.
2. **A clicked cell gets a ring, and Escape doesn't close the panel.** After a click on a row, focus stays on the clicked cell, not on the panel's heading, which `console-primitives` requires. The next key press rings that one cell, and Escape does nothing, because the panel hears keys only from inside itself.
3. **No pointer.** Every button, tab, segment, select and clickable row shows the arrow cursor.
4. **Audit trail is squeezed.** At 1280 wide with a decision open, a Rule cell runs to 11 lines and the time wraps. A screen can't size a column or keep it on one line.

Tier T1: console only, with no contract, schema or request-path change. It isn't T0, because `console-design-system`'s "tabbing to the other interactive primitives" says a Table's cell shows the ring.

## What changes

- **`Chip`** stays on one line. The Overview's wrapper goes.
- **Focus:** opening a row with the mouse leaves focus on the panel's heading, so Escape closes it. The keyboard ring is drawn on the row, never on one cell.
- **Pointer:** an enabled `Button`, `Tab`, segment, `Select` trigger and option, and a `Table` row when the table has `onRowAction`. A disabled `Button` keeps `not-allowed`.
- **`TableColumn`** gains `noWrap`. Audit trail's Time stays on one line, and its reason clamps to two lines.

## Against the mockup

Nothing here changes what the mockup draws (Thahsan's sort, on #472):

- **Matches it:** pills, times and the Overview's rule key on one line.
- **Moves closer to it:** the clamped reason.
- **Draws nothing it shows:** the pointer and the focus ring.

Anything that would look different goes to Nabeel before it's built.

## Non-goals

- Time formats and request wording (AURO-190), and the text, layout and icon components (AURO-191).
- The disabled buttons, and any restyling. The "AI look" is separate work.
- Removing cell focus. Arrow keys still move between cells (design.md, decision 2).
- A column width, which the ticket asks for and no screen needs after `noWrap` (design.md, decision 5).
- Resizable columns, and any change to the release branch already deployed.

## Blast radius

| Kind | Touched |
|---|---|
| Primitives | `console/src/shared/components/ui/`: `Chip`, `Button`, `Tabs`, `SegmentedControl`, `Select`, `Table`, `DetailPanel`, their tests and `focus-ring.test.tsx` |
| Views | Column settings in `DecisionTable` and `RecentDecisions`, which also loses its chip wrapper. `ApprovalTable`, `PolicyTable` and `EvidencePackTable` only if a column still wraps at 1280 |
| Tests | Vitest for each "(unit test)" scenario. `console/e2e/`: one mouse-open and Escape check |
| Specs | `console-design-system`: one requirement modified. `console-primitives`: one modified, three added |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:

- **AURO-190** (Kasun, plan merged in #473) changes the same table views' cells. In one cell they meet: this plan takes `whitespace-nowrap` off Recent decisions' time cell, where AURO-190 puts its `<time>`. Whoever lands second keeps both, AURO-190's `<time>` and mono class and this plan's `noWrap` on the column, as its plan says too.
- **AURO-191** (unassigned) depends on this change and AURO-190, and starts after both.
- No other plan in flight touches these primitives.
