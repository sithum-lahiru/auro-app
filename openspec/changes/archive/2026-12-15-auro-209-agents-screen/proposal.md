Tier: T1

# AURO-209: the Agents and MCP servers screen

Plane: AURO-209, "U-006a · Agents and MCP servers screen (read-only)", with AURO-303 as its Plan sub-ticket. Author: Kishon (`kishon`).

## Problem

`/agents` is a placeholder (AURO-213). Its rows are hard-coded Northwind content, and its buttons are disabled. The sprint plan of 10 Dec asks for the agent registry on a real tenant by the prospect demo on 18 or 19 Jan. It wants the registry's agents, with their owners, and the ones found but not registered. This is Kishon's Sprint 3 screen, so its plan goes to review before the break.

Tier T1: console only. The contract lands in AURO-208 (#593), and no contract, schema or request path changes here. No `console` scenario it changes is locked.

## What changes

- **`/agents` reads the registry.** One grid, with the columns Name, Type, Owner and Tools, replaces the placeholder's table. It has a row group for each list, as the mockup lists them:
  - **Agents:** `GET /api/v1/agents` with `source=declared&source=seeded`.
  - **MCP servers:** `GET /api/v1/mcp-servers`.
- **"Found, not registered" reads `GET /api/v1/agents?source=observed`.** Columns are Name, Type and First seen. It's its own requirement and its own task group, because it depends on Nabeel's decision 3, due Tue 15 Dec.
- **The placeholder's Agents files go.** `placeholders/` keeps Rules and Microsoft.

## Non-goals

- **Columns with no data behind them:** Can reach, Model, Review, Where found and Seen (AURO-208's non-goals).
- **Register and Block.** Writes aren't in this sprint.
- **The Microsoft inventory fields and usage per agent.** The Sprint 3 import and real-stats work add them to the contract, and then to this screen.
- **Serving the operations.** AURO-16 does that. The final PR waits for it.
- **The Models screen,** which stays in AURO-43.

## Blast radius

- **Console:**
  - `features/agents/`, new
  - `shared/components/ui/GroupedTable`, a new primitive for the grid's row groups
  - `routes/agents.tsx`
  - `features/placeholders/`, which loses its Agents files and its Agents rows
  - `e2e/direct-loads.spec.ts`
  - `routes/-placeholders.test.tsx`
- **Spec:** `openspec/specs/console/spec.md`.
- **No** API, Go, migration or sidebar change. Agents and MCP is already a live link.

## Depends on, and clashes

- **AURO-208** must be on `develop`, with its generated client and mocks, before any code here. Merge `develop` into the feature branch first.
- **AURO-16** serves the operations. The screen needs it for real data, not for its tests.
- **AURO-165 and the Microsoft screen** also edit `placeholders/`. Each deletes only its own files.
- **Plans in flight:** none of them touches `/agents`, `features/placeholders/` or the requirements below.
