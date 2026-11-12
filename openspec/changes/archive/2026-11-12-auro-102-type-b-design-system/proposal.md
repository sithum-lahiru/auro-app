Tier: T1

# AURO-102: the Type B design system in the console

Plane: AURO-102, "Integrate the Type B design system into the console". Author: Kishon (`kishon`).

## Problem

The console uses a placeholder theme: system fonts, generic oklch colours and no dark mode. Type B's design system, `@typeb/auro-design-system` 0.1.0 (from Outbound), is the look the 1 December demo should show. DM-003's screens (AURO-64) are being built on AURO-86's primitives now, so the look should land before the code freeze on Thu 26 November, while the screens can still absorb it.

Who has it: whoever builds or presents the demo screens. Why now: the screens are in review, and the freeze is close.

The package is not installable as a dependency. It is `private`, it isn't in any registry, and it exists only as a zip on Drive. It also ships its own components, which overlap with AURO-86's. This change takes the package's **tokens and fonts** only, and restyles AURO-86's primitives with them:

| Question on the ticket | Settled as |
|---|---|
| AURO-86 overlap | AURO-86's primitives and their props stay. Their classes move to the package's tokens and recipes. No package component is copied in |
| `success` and `warning` | Removed from `tokens.css`. `Chip` keeps its tone names, and they map onto the package's roles: success to `accent-soft`/`accent-text`, warning to `warn-soft`/`warn-text`, danger to `danger-soft`/`danger-text`, and neutral to `surface-2`/`ink-muted` (6.78:1 light, 5.61:1 dark) |
| React 18 peer dependency | Doesn't apply, because the package isn't installed |
| Next.js paths and `'use client'` | Don't apply. The values go into the existing `src/shared/styles/tokens.css`, without the package's `@source` line |
| `style=` in four files | Doesn't apply, because the components aren't copied in. `style` stays banned (ADR-016) |
| Toast and `UNSTABLE_Toast` | Out of scope. It's added when a screen needs it, following the package's pattern of keeping it to one file |

Dark mode follows the operating system through `prefers-color-scheme`. There's no toggle and no stored choice.

Tier T1: console only. There is no contract, schema or request-path change. There are two new dependencies, `@fontsource/funnel-sans` and `@fontsource/dm-mono`, both at 5.3.0 and licensed OFL-1.1. They're bundled and served from the console's own origin.

## Non-goals

- The package's components, including Badge, Tabs, Drawer, Toast and Icon. Each is built as a primitive when a screen needs it (ADR-016).
- A dark-mode toggle, or remembering a choice.
- The `tokens.json` and Figma pipeline, and the brand logo assets.
- U-001's full shell, and screens for scenes other than DM-003.
- AURO-64's own Views and Sections. Only the shared primitives and layout components are restyled here.

## Blast radius

| Kind | Touched |
|---|---|
| Console | `shared/styles/tokens.css`: new values for the nine names, the package's added roles, its type scale, radii and shadows, a dark block under `prefers-color-scheme`, `color-scheme: light dark` on `:root`, and the six `@fontsource` imports. `success*` and `warning*` are removed |
| Console | `index.html`: `<meta name="color-scheme" content="light dark">`, so a dark load doesn't flash white |
| Console | `shared/components/ui/`: `Button`, `Link`, `Select`, `Table`, `DetailPanel`, `Chip`, `Card`, `Spinner`, `DescriptionList` and their tests. The classes change, and the props don't |
| Console | `shared/components/layout/`: `EmptyState`, `SessionEnded` |
| Console | `package.json`, `yarn.lock`: the two `@fontsource` packages; `e2e/`: one smoke spec for fonts, dark mode and no external requests; a test that the built CSS references no external URL |
| Docs | ADR-016 records Type B as the token source, in a new Overrides section naming U-001's "tokens per mockups" (ADR-000), and its row in `docs/adrs/README.md` names U-001 under Overrides. This closes the package README's open question |
| Modules, tables, endpoints, jobs, flags | None |

Clashes:
- **AURO-86** must merge into `develop` first, because its primitives are what this change restyles. It also adds `success` and `warning` to `tokens.css`, which this change removes. AURO-86's plan doesn't change.
- **AURO-64**'s screens will change look once they're on `develop` alongside this change. Its Views get colour from primitives, never their own classes (ADR-016 point 3), so this change restyles them in one place. No AURO-64 View uses a colour class today.
- No other active plan touches `console/`.
