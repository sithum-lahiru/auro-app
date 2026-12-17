# Tasks: AURO-209 the Agents and MCP servers screen

Four stacked sub PRs into `AURO-209/kishon/AgentsScreen`, each with its tests and under 600 changed lines (design.md, decision 5). Then the final PR into `develop`.

## 0. Before code

- [x] 0.1 AURO-208 is on `develop`. Merge `develop` into the feature branch, run `yarn install` and `make generate`, and check that `useAgentsListInfinite` and `useMcpServersListInfinite` are in `shared/api`
- [x] 0.2 Nabeel's decision 3, due Tue 15 Dec. If it says no, amend the plan to remove "Found, not registered" and group 4. Done when the answer is in `deviations.md`, or the amendment has merged

## 1. The grouped table (sub PR `AURO-209/kishon/AgentsScreen-GroupedTable`)

- [x] 1.1 `GroupedTable` in `shared/components/ui/`, exported from its `index.ts`, with its tests: the columns, each group's heading row, its rows, a state row spanning the columns, its Load more row with the last failure's title, and focus on the first new row of the group that loaded more. This screen is the one that needs it (console `CLAUDE.md`)
- [x] 1.2 `make check` is green

## 2. The agents (sub PR `AURO-209/kishon/AgentsScreen-Agents`)

- [x] 2.1 `features/agents/` with its services, labels, `use-agents-list-query`, `RegistrySection` and `RegistryGrid` on `GroupedTable` with the Agents group, and their tests, and `AgentsScreen` with its test. Verify with the screen's scenarios for the agents, more than a page and an approver, with the agents half of "an empty registry" and "not served yet", and with "How the registry names its entries" for agents. Task 3.1 checks those two scenarios in full, once the MCP server list is there
- [x] 2.2 `routes/agents.tsx` renders the new screen. The placeholder's Agents files stay, unused, until group 3. Drop `/agents` from `-placeholders.test.tsx`. Verify with "The Rules and Microsoft placeholders" scenarios
- [x] 2.3 `direct-loads.spec.ts`'s `/agents` test stubs the agent list. Verify with `make e2e`
- [x] 2.4 `make check` is green

## 3. The MCP servers (sub PR `AURO-209/kishon/AgentsScreen-McpServers`)

- [x] 3.1 `use-mcp-servers-list-query`, and the MCP servers group in `RegistrySection` and `RegistryGrid`, with their tests. Verify with the screen's scenarios for the MCP servers, an empty registry and not served yet, and with "How the registry names its entries" for servers
- [x] 3.2 Delete the placeholder's `AgentsScreen`, its test, `RegistryTable`, `UnregisteredTable` and the Agents rows in `placeholder-rows.ts`, and drop `AgentsScreen` from `placeholders/index.ts`
- [x] 3.3 `direct-loads.spec.ts` also stubs the MCP server list, so "a direct load" sees both groups. `make check` and `make e2e` are green

## 4. Found, not registered (sub PR `AURO-209/kishon/AgentsScreen-Found`)

- [x] 4.1 `FoundAgentsSection` and `FoundAgentTable` with their tests, below the grid in `AgentsScreen`. Verify with the requirement's scenarios
- [x] 4.2 `make check` and `make e2e` are green

## 5. Close

- [x] 5.1 The walkthrough, "the seeded registry", once AURO-16 serves the operations, on the local stack or UAT. The final PR waits for it (design.md, decision 6)
- [x] 5.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [x] 5.3 The final PR into `develop` archives the change, with the `console` delta synced into `openspec/specs/`. Update the spec's opening summary, which still names `/agents` as a placeholder
