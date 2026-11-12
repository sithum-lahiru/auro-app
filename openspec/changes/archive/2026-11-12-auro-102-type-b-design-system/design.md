# Design: AURO-102 Type B design system

## Interfaces

No TypeSpec or `.proto` change, and no primitive's props change. `Chip`'s tones stay `neutral | success | warning | danger`.

**Source.** The package isn't in any registry or repo. Version 0.1.0 is `auro-design-system.zip` in the Drive folder "Auro / 01 Design System", linked from AURO-102. Its `globals.css` is the reference a reviewer diffs `tokens.css` against.

The token change, in `tokens.css`, is the package's `globals.css` with these edits:

```css
/* @typeb/auro-design-system 0.1.0, globals.css
   sha256 0c5207d67d3c7f442ea8a66b3048fc69f5d0226f1becc4ce2f71e2e0db60ab5e */
/* Removed: the package's @source line (no package components) and @custom-variant dark */
:root { color-scheme: light dark; }
@theme static {
  --color-*: initial;
  --color-canvas: var(--color-g-2);   /* the nine names keep their names, with Type B values */
  /* ...the package's roles, ramps, type scale, radii, shadows, as published in 0.1.0 */
}
/* Was `.dark { ... }`: dark follows the OS, so screens need no dark: classes */
@media (prefers-color-scheme: dark) {
  :root { --color-canvas: var(--color-g-11); /* ...the package's dark values */ }
}
```

**Restyling the primitives.** These recipes come from the package:

| Now | Becomes |
|---|---|
| `ring-accent` focus ring | `ring-focus` |
| Text in `text-accent` / `text-danger` | `text-accent-text` / `text-danger-text`. `accent` and `danger` are fills only |
| Input borders in `border-line` | `border-control-line` (3:1). `line` and `hairline` are separators |
| Solid chip fills | Soft tints, as `bg-*-soft text-*-text` |
| `rounded-lg`, `rounded-full` | `rounded-panel`, `rounded-pill` (the package's five radii) |
| `rounded-md` (Button, Select's trigger and popover), `rounded-sm` (Link) | Unchanged names. The package redefines them as 8px and 4px |
| `shadow-md` (Select's popover) | Unchanged name, with the package's value |
| Table head, rows | Head in `surface-2`, dividers in `hairline`, hover in `row-hover`, the selected row in `accent-soft`. The inset accent bar on the selected row stays |
| `bg-canvas` hovers (Button's secondary, Select's option) | `bg-row-hover` |
| `border-t-accent` (Spinner), `ring-offset-canvas` | Unchanged. `accent` is a fill, and `canvas` is still the page ground |

The package resets `--color-*` and `--text-*`, but not `--radius-*` or `--shadow-*`, so Tailwind's other radii and shadows still build. The build-output test checks every one the primitives use.

The type scale is the package's: 13px body, with `text-xs` at 11px and `text-sm` at 12px. The 13px is set on `body`, not `html`, and the sizes are in px, so rems and Tailwind's spacing don't change.

**Fonts.** Six `@fontsource` imports: Funnel Sans 400, 500, 600 and 700, and DM Mono 400 and 500. Each emits a `latin` and a `latin-ext` file, so the build has twelve: `funnel-sans-{latin,latin-ext}-{400,500,600,700}-normal` and `dm-mono-{latin,latin-ext}-{400,500}-normal`, each `.woff2`. Their `unicode-range` means an English page fetches only the `latin` ones.

**Later versions.** The comment at the top of `tokens.css` holds the version and the SHA-256 of the `globals.css` it copies. A new zip with a different hash is a new version to diff.

## Test strategy

T1, so there are no locked tests.
- **Vitest**, run by `make check`. Tests that assert classes, such as `Select`'s focus ring, move to the new tokens. A Chip test covers each tone's mapping, and one table-driven test covers the focus ring on every interactive primitive.
- **Build output**, run by `make check`. The registry serves the built bundle, not the dev server, so a Vitest test calls Vite's `build()` with `outDir` set to a fresh temporary directory. It runs with `// @vitest-environment node`, since `vitest.config.ts` defaults to jsdom. It fails if any CSS there has a `url()` or `@import` that starts with `http://`, `https://` or `//`, or if any of the twelve `.woff2` files is missing. It never builds into `internal/console/dist`, because `emptyOutDir` would delete the tracked `.gitkeep` and replace what the registry embeds.
- **Tokens exist.** The class tests run in jsdom, where Tailwind's CSS isn't applied, Biome doesn't check that a class has a token, and Tailwind silently emits nothing for one that doesn't. So the same build test also fails if the built CSS lacks a `--color-*`, `--radius-*` or `--shadow-*` variable that a class in `shared/components/` uses, or lacks a rule for a class the spec names. A dropped or misspelled role in `tokens.css`, or a class still on `success*` or `warning*`, fails `make check`.
- **Playwright**, run by `make e2e`. One smoke spec checks that, in light and dark colour schemes, the body's background and text match the tokens, the body font is Funnel Sans, and no request leaves the console's origin. It runs against the dev server, so it checks the rendering, and the build test above checks the shipped bundle.
- **Projector check** at the end of group 1, once the scale has changed and before group 2 restyles against it: the demo screens on a projector or a 1080p screen at a distance. A larger scale, if needed, is a Medium deviation in `deviations.md`.
- **Walkthrough** after `make up`, in both modes: K-001's loading, empty, error and denied states, the keyboard focus ring, and chip and muted-text contrast with a checker. The result is noted on the final PR.

## Non-functional requirements

- **Performance:** twelve woff2 files, fetched from the console's own origin with `font-display: swap`, and only for the subsets used. Nothing else changes.
- **Security:** no request leaves the console's origin. The build-output test checks the shipped bundle, and the e2e spec checks the running page.
- **Accessibility:** contrast follows the package's recorded ratios, with text at least 4.5:1 and controls at least 3:1, checked in the walkthrough. Status stays text first. Reduced motion is honoured by the package's base rule, and `Spinner` gets `motion-reduce:animate-none`, since that rule would otherwise spin it every millisecond.
- **Privacy:** N/A.

## Rollout, rollback and risks

This ships with the registry image (ADR-015), and rollback is reverting the PR.

- **Medium. A presenter's OS is set to dark**, so the demo shows dark mode unexpectedly. The presenter checks it as a line in the dry-run run sheet, which lives with the demo ticket.
- **Medium. AURO-86 lands late.** #112 is still open, and the freeze is Thu 26 November. If AURO-86 isn't on `develop` by Thu 19 November, group 1 ships alone, without the dark block or the Chip task: the nine kept names carry the new values in light mode. Dark mode and group 2 follow after the demo.
- **Low. Teal reads as "allowed" less clearly than green.** The chip text still says "Allowed", so meaning is never carried by colour alone.

Stop and amend if this plan needs any of these: copying in a package component, adding a toggle, or changing a primitive's props.

## Settled in review

From the plan review on #122, 10 November 2026:

- **Projector legibility.** Checked at the end of group 1. A larger scale is a Medium deviation.
- **AURO-64's text and focus classes.** None use colour classes. Views get colour from primitives, so this change restyles them in one place.
- **Picking up later versions.** The version and hash comment in `tokens.css` for now. Publishing the package to a registry is a follow-up for its owner.
