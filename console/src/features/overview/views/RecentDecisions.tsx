import { ResultChip } from "../../../shared/components/domain/ResultChip";
import { Who } from "../../../shared/components/domain/Who";
import { Table, type TableColumn } from "../../../shared/components/ui";
import { didWhat } from "../../../shared/utils/did-what";
import type { DecisionSummary } from "../services/overview-types";
import { recentTime } from "../utils/recent-time";

export type RecentDecisionsProps = { decisions: DecisionSummary[] };

// The mockup's columns, worded as Audit trail words them (design.md, decision 7).
const columns: TableColumn[] = [
  { id: "time", name: "Time", isRowHeader: true },
  { id: "who", name: "Who" },
  { id: "did", name: "Did what" },
  { id: "result", name: "Result" },
  { id: "rule", name: "Rule" },
];

function renderCell(decision: DecisionSummary, columnId: string) {
  switch (columnId) {
    case "time":
      return <span className="font-mono text-xs whitespace-nowrap">{recentTime(decision.at)}</span>;
    case "who":
      return <Who actor={decision.actor} onBehalfOf={decision.onBehalfOf} />;
    case "did":
      return didWhat(decision);
    case "result":
      return (
        <span className="whitespace-nowrap">
          <ResultChip kind={decision.kind} result={decision.result} />
        </span>
      );
    case "rule":
      return decision.rule ? (
        <span className="font-mono text-xs whitespace-nowrap text-ink-muted">
          {decision.rule.key}
        </span>
      ) : null;
  }
}

/** The newest decisions, read-only: Audit trail is where one is opened. */
export function RecentDecisions({ decisions }: RecentDecisionsProps) {
  return (
    <Table
      aria-label="Recent decisions"
      variant="flush"
      columns={columns}
      rows={decisions}
      rowKey={(decision) => decision.id}
      renderCell={renderCell}
    />
  );
}
