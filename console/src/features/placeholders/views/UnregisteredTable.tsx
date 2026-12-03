import { Button, Table, type TableColumn } from "../../../shared/components/ui";
import type { UnregisteredEntry } from "../constants/placeholder-rows";

export type UnregisteredTableProps = { entries: UnregisteredEntry[] };

const columns: TableColumn[] = [
  { id: "name", name: "Name", isRowHeader: true },
  { id: "whereFound", name: "Where found" },
  { id: "seen", name: "Seen", noWrap: true },
  { id: "actions", name: "" },
];

function renderCell(entry: UnregisteredEntry, columnId: string) {
  switch (columnId) {
    case "name":
      return (
        <span className="flex flex-col">
          <span className="text-ink">{entry.name}</span>
          <span className="text-xs text-ink-muted">{entry.note}</span>
        </span>
      );
    case "whereFound":
      return entry.whereFound;
    case "seen":
      return <span className="font-mono">{entry.seen}</span>;
    case "actions":
      return (
        <span className="flex gap-2">
          <Button variant="secondary" isDisabled>
            Register
          </Button>
          <Button variant="danger" isDisabled>
            Block
          </Button>
        </span>
      );
  }
}

/** Agents and MCP servers seen but not registered. Register and Block are disabled. */
export function UnregisteredTable({ entries }: UnregisteredTableProps) {
  return (
    <Table
      aria-label="Found, not registered"
      variant="flush"
      columns={columns}
      rows={entries}
      rowKey={(entry) => entry.name}
      renderCell={renderCell}
    />
  );
}
