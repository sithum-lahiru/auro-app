Tier: T1

# AURO-191: Shared text, layout and icon components, and semantic clean-up

Plane: AURO-191. Author: Piyal (`piyal`). From Thahsan's console audit on 30 Nov. Measured on `develop` at `b4025e47`.

## Problem

The console's structure is sound, but the same things are written out by hand on every screen, so the next screen copies them again. More screens are coming after the Tue 8 Dec demo.

1. **No text components.** `text-ink-muted` is written 42 times in 29 files, and the tile number's five classes four times, in two files. A section title is `text-lg` in `Card` and `DetailPanel` and `text-base` in `EmptyState` and `Dialog`, with nothing saying which is meant.
2. **Semantics.** `Card` is always a `<section>`, so untitled tiles are sections with no name, and `PendingBanner` nests one in another. `EmptyState` is a `<section>` with no name too. The sidebar's four group labels are `h2`s, ahead of the page's `h1`. Eight timestamps print as plain text, in the two detail panels, Policies' apply line and the Overview's newest pack. Approvals' Waiting wraps a length, "9 min", in a `<time>` whose `dateTime` is when it was asked.
3. **Repeats.** The list beside a sticky panel is built by hand four times. The stat tile is built twice. Three components each draw the same 15px line-icon `<svg>`, and `ApprovalTable` copies the sidebar's agent path because a feature can't import another. `Dialog` is exported and nothing uses it.

Tier T1: console only, with no contract, schema or request-path change.

## What changes

- **New primitives** in `shared/components/ui/`: `Heading`, `Text`, `Icon`, `StatTile` and `Time`. A new layout, `ListWithPanel`, in `shared/components/layout/`.
- **`Card`** is a `<div>` unless it has a title, and **`EmptyState`** is a `<div>`. **`Dialog`** is removed.
- **The sidebar's group labels** are plain text, and each list is still named by its label.
- **Every timestamp** is a `<time dateTime>`. **Waiting** is a `<span>` with the same title.
- **`LoadMoreTable`'s error** takes `text-danger-text`, as every other error does.
- The screens use the new pieces in place of their own classes and copies.

## Against the mockup

No visual change. Every screen is compared by screenshot before and after (design.md, Test strategy), with one known difference:

- **The Load more error's colour** moves from the fill red to the text red. The ticket asks for it, and the mockup draws no Load more error.

`Heading` keeps each title's size as it is today. `Icon` leaves `Select`'s ▾ and ✓ alone. Anything else that would look different goes to Nabeel before it's built.

## Non-goals

- Evening out title sizes, or any restyling.
- The Brand mark, which is a logo, not an icon.
- New screens, and any primitive no screen uses yet.
- A committed screenshot test in CI.
- Live refresh and moving times (AURO-192).

## Blast radius

| Kind | Touched |
|---|---|
| Primitives | `shared/components/ui/`: new `Heading`, `Text`, `Icon`, `StatTile`, `Time`. Changed `Card`, `DetailPanel`, `index.ts`. Removed `Dialog` and its test |
| Layout and domain | New `layout/ListWithPanel`. Changed `EmptyState`, `PageHeader`, `LoadMoreTable`, `ApprovalPanelView` |
| Features | `session`: `Sidebar`, `constants/screens.ts`, which imports the icon names, and `ScreenIcon` removed. `overview`, `approvals`, `decisions`, `policies` and `evidence`: Views and Containers that hold a repeated text role, a tile, an icon, a timestamp or the list-and-panel layout |
| Tests | Vitest for each new primitive and each "(unit test)" scenario. `console/e2e/direct-loads.spec.ts`: one assertion on `/overview`. `Sidebar.test.tsx` and `ScreenNavSection.test.tsx` stop looking for headings, and `ApprovalInboxSection.test.tsx` matches "by Jordan Blake" with no leading space |
| Specs | `console-primitives`: one requirement modified, four added. `console`: two added |
| Go, contracts, endpoints, tables, jobs, flags, dependencies | None |

Clashes:

- **AURO-192** (Kishon, final PR #501 open into `develop`) changes `ApprovalTable`, `PendingBanner`, `ApprovalPanelView` and `ApprovalInboxSection`, which this plan's last sub PR also changes. `-Screens` starts after #501 merges. #501 also adds tests to `ScreenNavSection.test.tsx`, where `-Shared` changes one earlier test, so that merge should be clean.
- **AURO-213** (Kishon, plan PR #503 open) lands on `develop` first, by Thu 3 Dec. It changes `session/constants/screens.ts`, where it adds three `href`s and task 1.1 changes the import, and `Sidebar.test.tsx`, where it counts live links and task 2.3 stops looking for headings. Whoever lands second merges both. It also gives `Select` an `isDisabled`, with a delta to another `console-primitives` requirement, and this plan leaves `Select` alone. Its `features/placeholders/` is left out of `-Screens` and of the screenshot set, because AURO-165 and AURO-209 delete those pages.
- **AURO-196** and **AURO-197** (Todo, no plan yet) will change the approval panel.
- No other plan in flight touches the console's source.
