# The console on the new Auro design system

Status: checked by a reviewer, for Sithum to approve. Nothing is built yet.

## Intent

Move the whole console from the purple Auro look to the new Auro Design System: deep teal, paper and ink, with copper highlights. Its source is the "Auro Design System (aurogovern.com)" artifact in Claude, version `1798551670-76e4`, synced from the Figma file `auroo-design-system`.

Sithum asked for the full look and to keep the console compact. The reason wasn't stated. This design assumes it's so the product and aurogovern.com look like one brand.

**Done** means every screen someone can open, in the sidebar or by address (`/approvals`, `/rules`, `/microsoft`), uses the new colours, fonts, icons, shapes and logo, no purple is left, and as many rows fit on a screen as today.

**Not included:** a dark theme (the system calls its own a proposal), page layouts, wording, what any screen does, and the made-up data. Overview, Audit Trail and Evidence keep their skeletons. Their real screens, set aside in the code, pick up the new tokens and components but aren't checked by eye.

**It has failed if** tables get taller, text gets harder to read, or two looks sit side by side.

**If the full look and compactness clash, compactness wins.** Where something would wrap or make a row taller at 1280px, first tighten its side padding, then set its text in Funnel Sans instead of Geist Mono.

## Approaches

| Approach | Trade-off |
|---|---|
| **A. New values under the console's existing token names, then restyle its own components (chosen)** | Most of the change is in one file, and screens hardly change. The console's names stay different from the system's, so a comment beside each one gives the system's name |
| B. Use the system's own components and stylesheet | An exact match, but they're sized for a website, there's no data table or dialog, and they would be a third set beside ours and Astryx |
| C. Rename every token to the system's names | Easier to compare later, but it touches nearly every screen with nothing to see for it |

Sithum chose the full look over colours and fonts only. A is the builder's call on how to get there.

## Colours

`tokens.css` keeps its role names. The purple ramp, the aurora and the logo gradient go, and the system's teal, copper, jade, neutral, red and blue ramps replace today's. All contrast figures were calculated from the token values.

| Console role | New value | Notes |
|---|---|---|
| `ground` | neutral-200, paper | Behind the sidebar, under slight copper and rose glows (`--background-image-glow`) |
| `canvas` | neutral-100 | The page behind everything, and read-only text boxes |
| `surface`, `raised` | neutral-50, white | Cards, tables, fields, the open sidebar item |
| `surface-2` | neutral-300 | Status tab strip, group rows |
| `line`, `hairline` | neutral-400 | Decorative |
| `control-line`, `field-line` | neutral-500 | Outlined buttons and fields. See Calls to check |
| `row-hover` | neutral-200 | Astryx's rows use this too, in place of 2.5% black |
| `ink`, `ink-muted` | neutral-950, neutral-700 | `ink-muted` is 6:1 or more on every ground |
| `ink-subtle` | neutral-600 | Table headers on white only, 4.6:1. It fails on paper |
| `ink-placeholder` | neutral-600 | The hint in an empty box or dropdown, on white only, 4.6:1 |
| `accent`, `-hover`, `-press` | teal-600, teal-700, teal-800 | White text, 7.9:1 |
| `accent-text` | teal-600 | Links and selected items |
| `accent-soft` | teal-100 | |
| `accent-tint` | Removed | Only the two waiting counts used it, and they turn copper |
| `brand`, `brand-ink` | copper-400, neutral-950 | Never white on copper |
| `brand-text`, `brand-soft` | copper-700, copper-100 | "Needs review" |
| `positive-text`, `-soft`, `-strong` | jade-600, jade-50, jade-200 | |
| `danger`, `-text`, `-hover` | red-500, red-500, red-600 | White text on the fill, 6.5:1 |
| `danger-soft`, `-strong` | red-100, red-200 | On `-strong` the cross is an icon, 4:1 |
| `warn-text`, `-mark` | copper-700, copper-600 | |
| `warn-soft`, `-tint` | copper-100, copper-100 | |
| `info-text`, `-soft` | blue-500, blue-100 | |
| `focus` | copper-600 | |
| `scrim`, `toast`, `toast-ink` | neutral-950 at 50%, neutral-950, neutral-200 | |
| `chart-1` to `chart-6` | teal-600, copper-500, red-400, jade-400, blue-400, neutral-600 | No screen draws them yet |

**Copper means a person is needed.** It marks waiting and needs-review states, keyboard focus, and the line under the open page tab. Main buttons are teal, as the system asks inside the product.

## Type

- **Funnel Sans** 400, 500 and 600 for text, buttons and labels. It's the default font.
- **Funnel Display** 400 for page titles and 300 for large figures, through a new `font-display` token.
- **Geist Mono** 400 and 500 for status chips, and wherever the console uses DM Mono today, such as ids and Audit Trail times. Dates in the Access Control, Policies and Inventory tables stay in Funnel Sans, so their columns keep their width.
- Large figures move from mono to Funnel Display, including the ones `MicrosoftTiles` sets itself.
- Small headings (12 to 16px) are Funnel Sans 500. Light type is too thin at that size.
- The size scale stays: 13px body, 27px page titles. The letter spacing and font features set for Funnel Display come off body text.
- A label and the smaller line under it have no gap between them, everywhere. Their line heights are the space.
- `@fontsource/funnel-sans` and `@fontsource/geist-mono` are added at `5.3.1`, beside the current `funnel-display` `5.3.1`. `@fontsource/dm-mono` is removed.

## Shape and depth

| Part | New shape |
|---|---|
| Buttons, icon buttons | 8px, flat. Heights stay 32px and 40px |
| Chips, counts | Fully round |
| Text boxes, dropdowns, sidebar items, icon tiles | 8px |
| Cards, tables, menus, status tabs | 12px |
| The panel behind each screen | 16px |
| Tooltips, the chosen option in a segmented control | 6px |
| Segmented controls | An 8px track |

The lit button edges go. Cards have a hairline and no shadow. Menus and dialogs have one soft ink-tinted shadow. Row heights and paddings stay as they are.

## Parts that change by hand

- **Sidebar:** plain paper. The open item is white. The waiting count is copper-700 on copper-100, open or not, and so is the one on Access Control's Approvals tab. On that tab it turns white on copper-700 on hover, as the pale fill is lost on the hover grey.
- **Logo:** the `on-paper` wordmark, at least 72px wide, replaces the symbol and the word "Auro". Collapsed, it's the app icon. Both are the system's own drawings, unaltered, and "Auro" stays as the name for screen readers. The collapse button works as it does now.
- **Account circle:** teal initials on clear glass (`--shadow-glass`), so the glow shows through. Nothing else has this finish.
- **Status tabs:** still folder tabs with a circle and a count. Waiting is copper, approved jade, blocked red.
- **Approve and reject in rows:** still a tick and a cross on green and red. Under the mouse or the keyboard, the solid colour with a white icon.
- **Buttons side by side:** the main one is always at the right end, with the secondary ones to its left. A main button, red ones included, is at least 60px wide.
- **Notes:** one that says what someone can't do, or what happens next, is a full-width banner. In a side panel it's under the header, and in the policy builder it's at the foot of the step. Hints that explain a field, and captions under a table, stay as text.
- **Chips:** the system's colours in Geist Mono 500, with their words always shown.
- **Icons:** Streamline's free Core Solid set, filled, as before this redesign. Core Line was tried first and dropped at Sithum's request, though the system draws its icons as lines.
- **Astryx's theme** (`auro-theme.ts`): the new accent value, 8px buttons with no raised edges, and the display font for page-level headings. Its secondary and destructive buttons change to match the console's own: outlined, and solid red with white text. Today they're a grey fill and a pale red one. It keeps taking everything else from our tokens.

## Checks

- `tokens.test.ts` expects the new font files, and a new test finds no purple and no aurora in the console's own stylesheet.
- Component tests that name a changed class are updated. No behaviour test changes. Locked tests aren't touched.
- `make check` passes, or its failures are the same ones as before the work.
- Every screen that opens, a side panel, a dialog and the collapsed sidebar are compared before and after in `yarn demo`, at 1280px and 1440px wide. The same number of rows fits.
- Text is at least 4.5:1, and icons and focus rings 3:1.

## Order

1. Tokens, fonts and the Astryx theme.
2. The shared components.
3. Icons, the logo and the sidebar.
4. A pass over each screen for anything left behind.
5. Documents: this file's final state, the look described in `2026-12-22-access-control-design.md`, and the header of `tokens.css`.

The work is on `sithum/Auro-First-Light`, cut from `sithum/Access-Control-Astryx`, which keeps the purple version.

## Calls to check

- **Field outlines stay soft.** The system asks for a darker one (neutral-600, 4.6:1). Sithum softened these on purpose, so this uses neutral-500, 1.6:1 on white.
- **Table header text stays light**, for the same reason.
- **Status tabs keep their folder shape**, which the system doesn't have.

- **Toggles** are Astryx's small ones, 32 by 20px, 12px from their text and level with its first line.
- **Reject and Deny on Access Control** are solid red with a cross, beside Approve with a tick. Block, and the button that confirms it, are solid red with the no-entry icon that marks a blocked result.

## Settled while building

- A ticked row is teal-50, not teal-100, so the icon's tile still shows on it.
- The line under the open page tab is copper-600 (`--color-lit`).
- Corners are a step tighter than the system's, and buttons aren't pills, at Sithum's request.
- The strip behind the status tabs is paper (`ground`), because `surface-2` looked harsh on a white panel.
- The panel each screen sits on is white (`surface`) with no border. Cards on it keep their hairline.

## To settle before merging to `develop`

This is on top of the list in `2026-12-22-access-control-design.md`.

1. ADR-016 and `openspec/specs/console-design-system` still name the Type B tokens and a dark mode. Both need changing.
2. The branch needs a Plane ticket, for its name and an approved plan that names the two new font packages.
3. The system asks for the Streamline credit on every page with its icons, or on a credits page. Today it's only in the repo.
