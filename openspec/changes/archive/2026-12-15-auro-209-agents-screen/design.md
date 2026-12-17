# Design: AURO-209 the Agents and MCP servers screen

## Interfaces

No contract change. The screen reads AURO-208's operations through the generated client:
- `useAgentsListInfinite`
- `useMcpServersListInfinite`

```
features/agents/
  index.ts                          AgentsScreen
  containers/AgentsScreen.tsx       PageHeader, the registry grid, then the found card
  sections/RegistrySection.tsx      both lists, a row group each, in RegistryGrid
  sections/FoundAgentsSection.tsx   source observed (group 4)
  views/RegistryGrid.tsx            GroupedTable's columns and cells for both lists
  views/FoundAgentTable.tsx
  hooks/use-agents-list-query.ts, use-mcp-servers-list-query.ts
  services/agent-types.ts           re-exports the generated types
  constants/labels.ts               Agent, Vendor agent, MCP server
```

This follows the Policies screen (ADR-017):
- Each list shows `Spinner` while loading, and `LoadProblem` for an error, with the Problem's title and Try again.
- An empty list shows `EmptyState`.
- The route keeps its admin and auditor guard.

In the grid, each of those states is a row in its group, spanning the columns, and a group with more pages ends in a Load more row. Neither shared table can carry that: `Table` takes one list into one body, and `LoadMoreTable` has one Load more below it. React Aria is imported only in `shared/components/ui/` (ADR-016), so the groups need a new primitive there:
- **`GroupedTable`** takes the columns and a list of groups. Each group has a heading, its rows with their key and cells, an optional state to show in place of its rows, and its own Load more, with the last failure's title.
- It draws each group as a heading row, then its rows or its state row, then its Load more row, the heading, state and Load more rows each one cell spanning the columns.
- After a group's Load more, focus moves to that group's first new row, as `LoadMoreTable` does.

`RegistryGrid` stays in `features/agents/views/` and only gives `GroupedTable` its columns and cells. The found card is a plain list, so it uses `LoadMoreTable`.

## Decisions

1. **One grid, two row groups.** The mockup has one table with a Type column, and AURO-208's decision 3 chose the same. It lists the agents and then the MCP servers, never interleaved, so the grid needs no shared sort or cursor. Each group is still its own list, so it loads, pages and fails on its own (decision 2). Reading both lists to the end into one table would instead need a partial-error state, one grid with half its rows and an error, which nothing in the console has. Agents leave Tools blank, and servers read "MCP server" in Type.
2. **Each group loads on its own.** Until AURO-16 serves the operations, each answers 503. That group then shows its error row, and the other group and the found card still render.
3. **Names fall back.**
   - An agent's name is `displayName`, then `key`, then `externalId`, then "Unnamed agent". An observed agent has no key or name, so `externalId` is what its row shows (AURO-208, decision 4).
   - A server's name is `displayName`, then `key`, then "Unnamed server". `McpServerSummary` has no `externalId`.
   - An owner is `refName(owner)`, or "No owner".
   - Type reads "Agent", "Vendor agent" or "MCP server". No label names a vendor (ADR-009).
4. **No vendor copy, and no "2027" chip.** The placeholder's "From Microsoft (Copilot Studio, Agent 365)" was placeholder copy only (AURO-213, decision 7).
5. **Four stacked sub PRs**, foundations first, so each stays under 600 lines with its tests, and the final PR has no cap. One list section, table and their tests come to about 280 lines on the Policies screen, and the placeholder's Agents files and rows are about 260 deleted lines, which count too. `Table`, `LoadMoreTable` and their tests are about 550 lines, so `GroupedTable` won't fit beside the Agents group.
   - `-GroupedTable` holds group 1: `GroupedTable` and its tests, about 450 lines.
   - `-Agents` holds group 2: the screen, `RegistryGrid` with the Agents group, the route switch and the e2e test, about 480 lines.
   - `-McpServers` holds group 3: the MCP servers group, and deleting the placeholder's Agents files, about 480 lines. Deleting them sits here, not in the droppable group.
   - `-Found` holds group 4, which can be dropped if decision 3 says no.
6. **The final PR waits for AURO-16.** The sub PRs merge into the feature branch meanwhile, and the final PR merges once AURO-16 serves the operations on `develop`. Then no release swaps the placeholder's rows for error states.

## Test strategy

- **Primitive tests** for `GroupedTable`: the heading, state and Load more rows, and focus after Load more.
- **View tests** (Vitest and Testing Library): the columns, the two groups in order, a group's state rows, and the name and owner fallbacks.
- **Section tests**, with Orval's MSW handlers:
  - the rows
  - cursor paging
  - the empty state
  - 403 with no Try again
  - 503 with the title and Try again
  - the request's `source` values
- **Playwright:** `direct-loads.spec.ts`'s `/agents` test stubs both operations.
- **Walkthrough:** once AURO-16 serves them, `/agents` on the seeded database shows Northwind's agents and the case system.

## Non-functional requirements

- **Performance:** each group pages, 50 rows at a time.
- **Security:** read-only. The API enforces the roles, and the route's guard only avoids a request.
- **Accessibility:**
  - The registry is one named grid. Each group opens with a heading row, and a row's name is its row header.
  - The states use the shared components, which are already accessible.
  - Load more moves focus to the first new row of its group.
- **Privacy:** an owner's name is shown to admin and auditor, who already see people in the audit trail.

## Rollout and rollback

It merges to `develop` once AURO-16 serves the operations (decision 6), and reaches UAT with the next release. To roll back, revert the squash commit, which brings the placeholder back.

## Risks

- **[AURO-16 isn't served by the 14 Jan freeze]** → the screen doesn't reach the demo, and the placeholder stays. Mitigation: ask Thahsan to schedule AURO-16 early in Sprint 3.
- **[AURO-208's shapes change in review]** → amend this plan before any code. Code starts only after AURO-208 merges.

## Settled in review

Thahsan answered these on 11 Dec.

- **The layout.** One grid with two row groups (decision 1), which keeps the mockup's look, so it doesn't wait for Nabeel.
- **Error states until AURO-16, and when to merge.** The final PR waits for AURO-16 (decision 6).
- **Thin columns.** Name, Type and Owner are what AURO-208's contract has, and its review accepted the rest as non-goals. Thahsan lists them for Nabeel, but they don't block this plan.
