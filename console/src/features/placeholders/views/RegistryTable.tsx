import { Chip, Table, type TableColumn } from "../../../shared/components/ui";
import type { RegistryEntry } from "../constants/placeholder-rows";

export type RegistryTableProps = { entries: RegistryEntry[] };

const columns: TableColumn[] = [
  { id: "name", name: "Name", isRowHeader: true },
  { id: "type", name: "Type" },
  { id: "owner", name: "Owner" },
  { id: "canReach", name: "Can reach" },
  { id: "model", name: "Model" },
  { id: "review", name: "Review", noWrap: true },
];

function renderCell(entry: RegistryEntry, columnId: string) {
  switch (columnId) {
    case "name":
      return <span className="font-semibold text-ink">{entry.name}</span>;
    case "type":
      return entry.type;
    case "owner":
      return entry.owner;
    case "canReach":
      return entry.canReach;
    case "model":
      return entry.model ?? <span className="text-ink-muted">—</span>;
    case "review":
      return <Chip tone={entry.reviewDue ? "warning" : "success"}>{entry.review}</Chip>;
  }
}

/** Every registered agent and MCP server, read-only: no row opens. */
export function RegistryTable({ entries }: RegistryTableProps) {
  return (
    <Table
      aria-label="Agents and MCP servers"
      columns={columns}
      rows={entries}
      rowKey={(entry) => entry.name}
      renderCell={renderCell}
    />
  );
}
