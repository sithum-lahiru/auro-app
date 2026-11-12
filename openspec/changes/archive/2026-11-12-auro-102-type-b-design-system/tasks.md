# Tasks: AURO-102 Type B design system

Three groups, each under 600 changed lines, as stacked sub PRs into `AURO-102/kishon/TypeBDesignSystem`. The code starts once AURO-86's final PR has merged into `develop`, or on Thu 19 November without it, as the AURO-86 risk in `design.md` sets out.

## 0. Start

- [x] AURO-86 is on `develop`, and `develop` is merged into the feature branch, or it's Thu 19 November and group 1 goes ahead alone

## 1. Tokens and fonts

- [x] Add `@fontsource/funnel-sans` and `@fontsource/dm-mono` at 5.3.0, pinned
- [x] `tokens.css`: the package's values for the nine names, its roles, scale, radii and shadows, and the six font imports, with no `@source` line, a version and SHA-256 comment at the top, and `color-scheme: light dark` on `:root`
- [x] `index.html`: `<meta name="color-scheme" content="light dark">`
- [x] The dark values under `prefers-color-scheme: dark`, with `success*` and `warning*` removed
- [x] `Chip`: the tones mapped as the spec says, neutral included, with a test for each tone
- [x] A build-output test in the node environment, building into a temporary directory and never `internal/console/dist`: the output has the twelve `.woff2` files, no CSS points outside the origin, and every token and class the primitives use exists
- [x] `make check` passes
- [x] The projector check in `design.md`, with any scale change logged in `deviations.md` (skipped, see `deviations.md`)

## 2. Restyle the primitives

- [x] `Button`, `Link`, `Select`, `Table`, `DetailPanel`, `Card`, `Spinner`, `DescriptionList`: `ring-focus`, the `*-text` tokens, `control-line` on inputs, the five radii, and the table recipe
- [x] `EmptyState`, `SessionEnded`: the same
- [x] `Spinner`: `motion-reduce:animate-none`
- [x] A table-driven test for `ring-focus` on every interactive primitive
- [x] Tests that assert classes move to the new tokens, and `make check` passes, the token check included

## 3. Check and close

- [x] An e2e smoke spec for light, dark, Funnel Sans and no external requests, run with `make e2e`
- [x] ADR-016 records Type B as the token source, with an Overrides section naming U-001's "tokens per mockups", and its `docs/adrs/README.md` row names U-001 under Overrides
- [x] The walkthrough in `design.md`, in both modes, with the distance check moved from group 1 (`deviations.md`), noted on the final PR
- [x] `/self-review`, then the final PR into `develop` archives this change
