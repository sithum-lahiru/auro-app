# Tasks: AURO-191 shared components

About 1,000 changed lines with tests, so three stacked sub PRs into the feature branch, `-Primitives`, `-Shared` and `-Screens`, and one final PR. `-Primitives` came to about 550 lines with task 1.1 alone, so tasks 1.2 to 1.4 are their own sub PR, `-Parts`, between `-Primitives` and `-Shared`.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR
- [x] 0.2 Write the throwaway screenshot spec, with `page.clock` fixed and `stubApi` copied from `direct-loads.spec.ts`, and take the baselines on `develop`. Check: 40 screenshots, at 1280 and 1440, in light and dark: the five screens, the four with a panel again with it open, and Approvals' Decided tab with the decided approval open

## 1. The primitives (first, `-Primitives` for 1.1, then `-Parts` for 1.2 to 1.4)

- [x] 1.1 `Heading`, with its outline rule, `Text`, and `Icon`, with its tone, with `ScreenIconName` moved to `Icon`, and `ScreenIcon` and `screens.ts` importing it from there. Check: "a small second-level heading" and "an icon by name" pass
- [x] 1.2 `Time`, with its variants. Check: "a full timestamp" and "a recent timestamp" pass
- [x] 1.3 `StatTile` and `ListWithPanel`. Check: a unit test each, with the "—" for a missing value and the panel's box absent with no panel
- [x] 1.4 `Card`: a `<div>` with no title. Check: "an untitled card" and "a titled card" pass
- [x] 1.5 Screenshot run, on each of the two. Check: no difference from the baselines

## 2. Shared components and the sidebar (second, `-Shared`)

- [x] 2.1 `Card`, `DetailPanel`, `EmptyState` and `PageHeader` use `Heading`, each at its size today and none passing `outline-none`, and `EmptyState` is a `<div>`. Check: their tests pass unchanged
- [x] 2.2 `LoadMoreTable`'s error takes `text-danger-text`. Check: its test finds the class
- [x] 2.3 `Sidebar`: labels as `<p>`, `Icon` in place of `ScreenIcon`, which goes. Check: "the sidebar has no headings" passes, in `Sidebar.test.tsx` and `ScreenNavSection.test.tsx`, and "the first heading on a screen" passes in `direct-loads.spec.ts`
- [x] 2.4 Remove `Dialog` and its test, kept out of `-Primitives` for its size. Check: `make check` passes
- [x] 2.5 Screenshot run. Check: no difference from the baselines

## 3. The screens (third, `-Screens`, after #501)

- [x] 3.1 Merge `develop` with AURO-192 and AURO-213 in it. Check: `make check` passes on the feature branch
- [x] 3.2 `ListWithPanel` in `DecisionsScreen`, `PoliciesScreen`, `ApprovalInboxSection` and `OverviewScreen`. Check: their tests pass unchanged
- [x] 3.3 `StatTile` in `SummaryTiles` and `PolicyTiles`. Check: both "the tiles" scenarios still pass
- [x] 3.4 `Time` for the eight plain timestamps and the two hand-written ones it replaces, Waiting as a `<span>` on pending and closed rows, and `Icon` in `ApprovalTable` and `ApprovalPanelView`. Check: "a decision's detail", "Waiting" and "no copies" pass, and `ApprovalInboxSection.test.tsx`'s "by Jordan Blake" match is the only existing assertion changed
- [x] 3.5 `Text` where a variant matches a View's classes exactly, leaving `features/placeholders/` alone. Check: the Views' tests pass unchanged
- [x] 3.6 Screenshot run. Check: no difference from the baselines, taken again on `develop` with AURO-192 in it

## 4. Close

- [x] 4.1 By hand on `make up`: a keyboard and VoiceOver pass over the sidebar and one screen. Check: what VoiceOver reads for the sidebar's groups, named on the final PR with the screenshot run's result
- [x] 4.2 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change
