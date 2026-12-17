import type { ReactNode } from "react";
import {
  GroupedTable,
  type GroupedTableLoadMore,
  type TableColumn,
  Text,
} from "../../../shared/components/ui";
import { entryTypeLabels } from "../constants/labels";
import type { AgentSummary, McpServerSummary } from "../services/agent-types";
import { agentName, agentTypeLabel, ownerName, serverName } from "../utils/entry-names";

/** One list's part of the grid: its rows, or the state shown in their place. */
export type RegistryGroup<T> = {
  rows: T[];
  state?: ReactNode;
  loadMore?: GroupedTableLoadMore;
};

export type RegistryGridProps = {
  agents: RegistryGroup<AgentSummary>;
  servers: RegistryGroup<McpServerSummary>;
};

const columns: TableColumn[] = [
  { id: "name", name: "Name", isRowHeader: true },
  { id: "type", name: "Type" },
  { id: "owner", name: "Owner" },
  { id: "tools", name: "Tools" },
];

/**
 * The registry as one grid, the agents and then the MCP servers, a row group
 * per list (design.md, decision 1). Agents leave Tools blank.
 */
export function RegistryGrid({ agents, servers }: RegistryGridProps) {
  return (
    <GroupedTable
      aria-label="Agents and MCP servers"
      columns={columns}
      groups={[
        {
          id: "agents",
          heading: "Agents",
          state: agents.state,
          loadMore: agents.loadMore,
          rows: agents.rows.map((agent) => ({
            id: agent.id,
            cells: {
              name: agentName(agent),
              type: agentTypeLabel(agent),
              owner: ownerName(agent.owner),
              tools: null,
            },
          })),
        },
        {
          id: "servers",
          heading: "MCP servers",
          state: servers.state,
          loadMore: servers.loadMore,
          rows: servers.rows.map((server) => ({
            id: server.id,
            cells: {
              name: serverName(server),
              type: entryTypeLabels.mcpServer,
              owner: ownerName(server.owner),
              tools: <Text variant="mono">{server.toolCount}</Text>,
            },
          })),
        },
      ]}
    />
  );
}
