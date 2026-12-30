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
| `row-hover` | neutral-200 | Menus, lists and buttons under the mouse |
| `table-hover` | neutral-100 | A row in any table under the mouse, softer so its text, chips and initials stand out |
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
- **Funnel Display** 400 for page titles and 300 for large figures, through a new `font-display` token. In an evidence report, the title and the large figures are 600.
- **Geist Mono** 400 and 500 wherever the console used DM Mono, such as ids and fingerprints, but never in a chip. Dates in the Access Control, Policies and Inventory tables stay in Funnel Sans, so their columns keep their width.
- **Dates and times** read the same everywhere: "26 Dec, 2026", and with a time, "26 Dec, 2026 - 6:32PM". The year always shows, and there's no short form for today. They're in the viewer's time zone, and one in UTC ends with "UTC". `shared/utils/format.ts` is the only place that writes them, date pickers included. A length of time stays in words ("2 hr ago"), and a whole month is "Dec 2026". CSV and Excel files that list events keep "2026-12-26 18:32:00", so a spreadsheet can sort them. This replaces the 24-hour form in the console spec.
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
- **People:** always their two initials, never a picture, because Auro has no way to get one. In a table they're teal on `--color-surface-2`, in a 32px square with 8px corners like the icon tiles in rows, and the name shows on hover. When the row lights up, they get a 2px white stroke. A name of one word gives its first two letters. More about them, such as the agent they used, goes under the name in that tooltip, the name in bold and the rest in regular. An ID a vendor sends in place of a name gets a "#", and an agent working on its own gets the agent icon. `PersonAvatar` does this everywhere but the sidebar.
- **Account initials:** teal initials on clear glass (`--shadow-glass`), so the glow shows through. Nothing else has this finish.
- **Tables:** every heading sorts by its column, with the same chevrons, and the lit one shows the order. The buttons on each row are icons under the heading "Actions", with their names on hover. They come first, after any tick boxes, and both stay in view when the table scrolls sideways. A row that opens something opens from a click anywhere on it, lights up under the mouse and shows the hand. Its buttons, tick boxes and links keep their own jobs, and for a keyboard the row's name is what opens it. A row with nothing to open, such as a failed evidence pack, does none of this. Who owns or made something is the last column, headed "Owner" or "Creator". In Audit Trail it's "Origin", who or what an action came from. A page's button for making something is "Create New". The tables inside an evidence pack don't sort, so they match its files. One component, `SortedTable`, does this for every table.
- **Over every table:** a search at the left, always, then any dropdowns that narrow the list. At the right end, in this order: the day filter, Export if the list can be saved, and the main button. Export is an icon button that opens a list of formats, and it's turned off when nothing is listed. `TableBar` lays this out, and `StatusSection`, the card every full table sits in, can't be used without a search. Three kinds of table have none: Recent decisions on Overview, whose "Show all" opens Audit Trail and its search, the short "What changes" list in the policy panels, and those inside an evidence pack.
- **Status tabs:** still folder tabs with a circle and a count. Waiting is copper, approved jade, blocked red. In Audit Trail every result has its own colour, on its tab, chip and chart: allowed jade, blocked red, flagged copper, sent for approval plum, changed blue. Inventory does the same: approved jade, review overdue plum, review due soon blue, not reviewed copper, blocked red, and a review date has its status's colour. Plum (`asked-text`, `asked-soft`) is ours, since the system has no fifth status colour.
- **Approve and reject in rows:** still a tick and a cross, the cross drawn at 80% so the two look the same size, on green and red. Under the mouse or the keyboard, the solid colour with a white icon. Trying a failed evidence pack again is quieter: an outlined button like Download, with a red icon.
- **Why something failed:** an info icon in its badge, with the reason in a tooltip, not a line under the badge.
- **Buttons side by side:** the main one is always at the right end, with the secondary ones to its left. A main button, red ones included, is at least 60px wide.
- **Notes:** one that says what someone can't do, or what happens next, is a full-width banner. In a side panel it's under the header, and in the policy builder it's at the foot of the step. A policy's panel says what its status means in a plain grey strip under the header, with no icon or title, and the button at its right end says the status and opens the others. Hints that explain a field stay as text. Nothing is written under a table.
- **Chips:** the system's colours in Funnel Sans 500, never Geist Mono, though the system sets its own that way. Their words always show. A chip has 3px above and below its text and 8px at its sides. It starts with a filled 7px circle in the colour its status has on the tabs, so a status looks the same on a tab, in a column and in a side panel. A status or result in a table is always a chip, never an icon and words. A count in a table, such as a pack's gaps, is a plain number. `StatusCircle` draws the circle on both.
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
