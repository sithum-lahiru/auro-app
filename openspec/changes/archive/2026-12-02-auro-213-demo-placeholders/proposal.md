Tier: T1

# AURO-213: Placeholder Rules, Microsoft, and Agents and MCP servers pages

Plane: AURO-213. Author: Kishon (`kishon`). Piyal makes the recording, which this plan leaves out.

## Problem

Nabeel demos the console on Thu 3 Dec. Three screens he wants to show, Rules, Microsoft, and Agents and MCP servers, are disabled items in the sidebar, and their real screens (AURO-165, AURO-209, and the Microsoft screen on AURO-208's contract) aren't built. He wants them on screen now, laid out as `Auro_UI_Mockups.html` draws them, with the mockup's own Northwind content. This is quick and dirty on purpose.

Tier T1: console only, with no contract, schema or request-path change. It isn't T0, because the console spec's "the frame" scenario and two sidebar requirements name the five live links, and this adds three.

## What changes

- Three routes, `/rules`, `/microsoft` and `/agents`, each a static page drawn from the mockup, with hard-coded rows and no API call.
- Rules, Agents and MCP, and Microsoft in the sidebar get an `href`, so they're live links.
- Every button on the three pages, such as Register, Block, Open in Git and Add to review, is drawn disabled.
- The pages carry no "sample data" marking, as Kishon decided on 2 Dec. They look like the mockup until the real screens replace them.

## Non-goals

- The real screens, their contract (AURO-208) and any API, schema or request-path change.
- Any button or filter that does something, and opening a row. The Rules page shows Rule 2 in a card beside the table, where the mockup draws its panel, and nothing opens.
- Loading, empty and error states. Nothing loads.
- Piyal's shorter recording for Nabeel. The ticket tracks it.
- The mockup's other unbuilt screens, such as Models, Catalogue and Costs and keys.

## Blast radius

| Kind | Touched |
|---|---|
| Routes | `console/src/routes/`: `rules.tsx`, `microsoft.tsx`, `agents.tsx`, and the generated `routeTree.gen.ts` |
| Feature | New `console/src/features/placeholders/`: one container per page, its views, and the placeholder rows in `constants/` |
| Sidebar | `console/src/features/session/constants/screens.ts`: three `href`s. `Sidebar.test.tsx` follows |
| Primitive | `console/src/shared/components/ui/Select.tsx`: an optional `isDisabled`, with a test in `Select.test.tsx` |
| Tests | Vitest for each "(unit test)" scenario. `console/e2e/smoke.spec.ts`: the frame's live links, and a direct load of each page |
| Specs | `console`: three requirements modified, one added. `console-primitives`: one modified |
| Go, contracts, endpoints, tables, jobs, flags | None |

Clashes:

- **AURO-192** (Kishon, final PR #501 open) changes other requirements in the same `console` spec. Whoever lands second merges the spec file and regenerates `routeTree.gen.ts`.
- **AURO-191** (Piyal, plan PR #502 open) changes `screens.ts` and `Sidebar.test.tsx`, and the `Card`, `EmptyState` and `PageHeader` these pages use. This plan lands first, for Thu 3 Dec, and AURO-191 merges `screens.ts` and `Sidebar.test.tsx` and keeps the placeholders building. #502 already leaves `features/placeholders/` out of its `-Screens` sub PR and its screenshots, because the pages are deleted soon. Its "Times are marked up for what they are" would also cover the placeholders' fixed times, such as 10:51 and "Signed 1 Oct", which are text with no date behind them, so #502 is asked to exempt `features/placeholders/` from it. #502 leaves `Select` alone, so the two plans don't change the same primitive.
- **AURO-165, AURO-209 and the Microsoft screen** will replace these pages. Each deletes its placeholder from `features/placeholders/`, and the last one deletes the folder. The Microsoft screen has no ticket yet, so whoever raises it gives it the line to delete `MicrosoftScreen`. No branch for any of them exists yet.
