import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import { type TableColumn, Time } from "../../../shared/components/ui";
import type { AgentSummary } from "../services/agent-types";
import { agentName, agentTypeLabel } from "../utils/entry-names";

export type FoundAgentTableProps = {
  agents: AgentSummary[];
} & Pick<
  LoadMoreTableProps<AgentSummary>,
  "hasMore" | "isLoadingMore" | "onLoadMore" | "loadMoreError"
>;

const columns: TableColumn[] = [
  { id: "name", name: "Name", isRowHeader: true },
  { id: "type", name: "Type" },
  { id: "firstSeen", name: "First seen", noWrap: true },
];

function renderCell(agent: AgentSummary, columnId: string) {
  switch (columnId) {
    case "name":
      return agentName(agent);
    case "type":
      return agentTypeLabel(agent);
    case "firstSeen":
      return agent.firstSeenAt ? <Time at={agent.firstSeenAt} /> : null;
  }
}

/** The agents Auro has seen that nobody declared, a page at a time, inside the found card. */
export function FoundAgentTable({ agents, ...paging }: FoundAgentTableProps) {
  return (
    <LoadMoreTable
      aria-label="Found, not registered"
      columns={columns}
      rows={agents}
      rowKey={(agent) => agent.id}
      renderCell={renderCell}
      variant="flush"
      {...paging}
    />
  );
}
