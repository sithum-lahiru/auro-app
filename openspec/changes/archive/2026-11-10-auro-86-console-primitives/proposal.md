Tier: T1

# AURO-86: console UI primitives for the demo

Plane: AURO-86, "Console UI primitives for the demo (ADR-016)". Author: Kishon (`kishon`).

## Problem

DM-003 (AURO-64) builds the decisions, approvals and evidence screens for Scene 5 of the 1 December demo. Its groups 4 and 5 need a table, a result chip, filter selects and a card, and `develop` has only `Button` and `EmptyState`. ADR-016 says the demo's primitives are planned apart from DM-003's points, so this ticket supplies them.

Who has it: whoever builds DM-003's screens. Why now: the code freeze is Thu 26 November, and groups 4 and 5 can't start without these primitives.

Review of this plan (#96) found that banning `className` on primitives turns every one-off layout need into a new variant. So this change also amends ADR-016: every primitive, `Button` included, takes a `className` for layout, and `style` stays banned.

Tier T1: console only. No contract, schema or request-path change, and no new dependency, because `react-aria-components` is already installed.

## Non-goals

- The screens, Sections and routes themselves. Those belong to DM-003.
- The other primitives in ADR-016's set of about fifteen, such as Tabs, TextField, Dialog and Toast. Each one is added when a screen needs it.
- A gallery or Storybook page.
- Dark mode, or any change to the existing tokens.
- New lint rules. ADR-016's rules are already in `biome.json`.

## Blast radius

| Kind | Touched |
|---|---|
| Console | New in `shared/components/ui/`: `Table`, `Chip`, `Select`, `Card`, `DetailPanel`, `Link`, `RouterBridge`, `Spinner`, `DescriptionList`, each with a `.test.tsx`; `index.ts` exports them |
| Console | Changed: `shared/styles/tokens.css` gains success and warning tones; `routes/__root.tsx` wraps `RootPage` in `RouterBridge`; `Button` takes `className` for layout (ADR-016) |
| Docs | `docs/adrs/adr-016-use-tailwind-and-react-aria-for-ui-components.md`: point 3 allows a layout `className`; `console/CLAUDE.md` Styling says the same |
| Modules, tables, endpoints, jobs, flags | None |

Clashes: AURO-64 (plan in review) uses these primitives, and touches no file listed above. AURO-64's plan (#52) names AURO-86 as its primitives ticket, in a commit before #52 merges. No other active plan touches `console/`.
