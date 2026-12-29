# First Light Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Move the console from the purple Auro look to the teal, paper and copper one, without making it less compact.

**Architecture:** New values go in under the token names screens already use, so most screens change without edits. The shared components, icons, logo and sidebar are then restyled by hand, and Astryx's theme follows the same tokens.

**Tech Stack:** Vite, React 19, Tailwind v4, React Aria Components, Astryx, Vitest.

**Spec:** [2026-12-30-first-light-design.md](../specs/2026-12-30-first-light-design.md). Its tables hold every value, and aren't repeated here.

## Global Constraints

- Branch `sithum/Auro-First-Light`. Sithum approves each commit, so tasks end with checks, not commits.
- Only two packages are added: `@fontsource/funnel-sans` and `@fontsource/geist-mono`, both `5.3.1`. `@fontsource/dm-mono` is removed.
- Text size, row height and vertical padding don't change.
- No edits to `tests/acceptance/`, `docs/pack/`, `src/generated/` or `shared/api/`.
- The `style` prop stays banned, and React Aria stays in `shared/components/ui/`.

## Review Focus

1. A long label in a pill button at 1280px stays on one line. Checked by eye in Task 4.
2. A three-digit waiting count, open and collapsed, stays inside its badge. Checked by eye in Task 4.
3. A name in Latin Extended letters, such as "Zoë Łukasz", uses the bundled font. The `latin-ext` files are in Task 1's font test.
4. The logo has the name "Auro" for screen readers in both sidebar states. Test in Task 3.
5. An icon drawn as lines still takes its colour from the text around it. Test in Task 3.

---

### Task 0: Baseline

- [x] Run `typecheck`, `test` and `biome ci console`, and keep the failures.
- [x] Screenshot each screen, a side panel and a dialog at 1280 and 1440px, and record table row heights.

### Task 1: Tokens, fonts and Astryx's theme

**Files:** `console/package.json`, `yarn.lock`, `console/src/shared/styles/tokens.css`, `tokens.test.ts`, `console/src/shared/components/astryx/auro-theme.ts`

**Produces:** `--font-display`, `--font-sans` (Funnel Sans), `--font-mono` (Geist Mono); radii `tag` 8px, `md` 12px, `panel` 16px, `frame` 20px, `pill` 9999px. Removed: `--color-accent-tint`, `--color-violet-*`, `--background-image-aurora`, `--background-image-logo`, `--shadow-button`, `--shadow-button-soft`, `--shadow-glass`.

- [x] In `tokens.test.ts`, expect `latin` and `latin-ext` files for `funnel-display` 300, `funnel-sans` 400, 500, 600 and `geist-mono` 400, 500. Add a test, "has nothing left of the purple look": the `index-*.css` file has no match for `/violet|aurora|#6c12ba|#732cbf|dm-mono/i`. Run it: it fails.
- [x] Change the packages and the token file.
- [x] Point Astryx's accent at `#165a60`, and its buttons at pill corners, no shadow, an outlined secondary and a solid red destructive.
- [x] Remove the classes that used a removed token. Run it: it passes.

### Task 2: Shared components

**Files:** in `console/src/shared/components/ui/`: `Button`, `IconButton`, `Chip`, `Tabs`, `SegmentedControl`, `Select`, `Menu`, `Heading`, `Text`, and their tests; `features/placeholders/views/MicrosoftTiles.tsx`; `astryx/StatusFilter.tsx`; the row buttons in `features/access/views/PermissionTable.tsx`

- [x] Update each test that names a changed class first, and see it fail.
- [x] Buttons: `rounded-pill`, flat. Icon buttons round. `Chip`: `font-mono`. Page headings: `font-display font-light`. Smaller headings: `font-medium`. Large figures: `font-display font-light`. Tabs and segments: a round track and option.

### Task 3: Icons, logo and sidebar

**Files:** `ui/core-paths.ts`, `ui/Icon.tsx`, `Icon.test.tsx`, `features/session/views/Brand.tsx`, new `Brand.test.tsx`, `CurrentUser.tsx`, `Sidebar.tsx`, `SessionFrame.tsx`, `features/access/sections/TabsSection.tsx`, `third_party/streamline-core/README.md`

**Produces:** `corePaths: Record<CoreName, string[]>`, each string one stroked path on the 14px grid.

- [x] Tests: `Icon` renders an `svg` with `fill="none"` and `stroke="currentColor"`. `Brand` has the text or label "Auro" exactly once, open and collapsed. They fail.
- [x] Copy the 33 line drawings from `@iconify-json/streamline` `1.2.5`, by script, and draw them as strokes.
- [x] Put in the wordmark and app icon, unaltered. Restyle the count, the account circle and the ground.

### Task 4: Every screen

- [x] Compare with Task 0 at both widths: `/overview`, `/access`, its Approvals tab, panel and dialogs, `/decisions`, `/policies` and its library, `/agents`, `/evidence`, `/approvals`, `/rules`, `/microsoft`, and the collapsed sidebar. Row heights match Task 0.
- [x] Fix leftovers. Measure text and icon contrast on the rendered pages.

### Task 5: Checks and documents

- [x] `typecheck`, `test`, `biome ci console` and both builds pass, or fail only as in Task 0.
- [x] Update the design doc's status, and the look described in `2026-12-22-access-control-design.md`.
