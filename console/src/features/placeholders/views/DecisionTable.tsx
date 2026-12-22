import {
  Button,
  Chip,
  type ChipTone,
  Table,
  type TableColumn,
} from "../../../shared/components/ui";
import type { DecisionResult, LiveDecision } from "../constants/placeholder-rows";

export type DecisionTableProps = {
  label: string;
  /** The first column's name, such as "Agent and action". */
  first: string;
  rows: LiveDecision[];
  /** Flagged rows end in a disabled Add to review, live ones in their time. */
  kind: "live" | "flagged";
};

const tones: Record<DecisionResult, ChipTone> = {
  Allowed: "success",
  Blocked: "danger",
  Flagged: "warning",
};

/** One of the Microsoft page's two tables, read-only: no row opens. */
export function DecisionTable({ label, first, rows, kind }: DecisionTableProps) {
  const columns: TableColumn[] = [
    { id: "action", name: first, isRowHeader: true },
    { id: "result", name: "Result" },
    kind === "live" ? { id: "time", name: "Time", noWrap: true } : { id: "review", name: "" },
  ];
  return (
    <Table
      aria-label={label}
      variant="flush"
      columns={columns}
      rows={rows}
      rowKey={(row) => row.action}
      renderCell={(row, columnId) => {
        switch (columnId) {
          case "action":
            return (
              <span className="flex flex-col">
                <span className="text-ink">{row.action}</span>
                <span className="text-xs text-ink-muted">{row.why}</span>
              </span>
            );
          case "result":
            return <Chip tone={tones[row.result]}>{row.result}</Chip>;
          case "time":
            return <span className="font-mono">{row.time}</span>;
          case "review":
            return (
              <Button variant="secondary" size="sm" className="whitespace-nowrap" isDisabled>
                Add to review
              </Button>
            );
        }
      }}
    />
  );
}
