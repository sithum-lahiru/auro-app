import { ResultChip } from "../../../shared/components/domain/ResultChip";
import { Who } from "../../../shared/components/domain/Who";
import { Table, type TableColumn } from "../../../shared/components/ui";
import { didWhat } from "../../../shared/utils/did-what";
import { formatRecent, formatTime } from "../../../shared/utils/format";
import type { DecisionSummary } from "../services/overview-types";

export type RecentDecisionsProps = { decisions: DecisionSummary[] };

// The mockup's columns, worded as Audit Trail words them (design.md, decision 7).
// Time and the rule key stay on one line, as the mockup draws them.
const columns: TableColumn[] = [
  { id: "time", name: "Time", isRowHeader: true, noWrap: true },
  { id: "who", name: "Who" },
  { id: "did", name: "Did what" },
  { id: "result", name: "Result" },
  { id: "rule", name: "Rule", noWrap: true },
];

function renderCell(decision: DecisionSummary, columnId: string) {
  switch (columnId) {
    case "time":
      // The time alone for today, as the prototype's card has it, with the date in the title.
      return (
        <time
          dateTime={decision.at}
          title={formatTime(decision.at)}
          className="font-mono text-xs whitespace-nowrap"
        >
          {formatRecent(decision.at)}
        </time>
      );
    case "who":
      return <Who actor={decision.actor} onBehalfOf={decision.onBehalfOf} />;
    case "did":
      return didWhat(decision);
    case "result":
      return <ResultChip kind={decision.kind} result={decision.result} />;
    case "rule":
      return decision.rule ? (
        <span className="font-mono text-xs text-ink-muted">{decision.rule.key}</span>
      ) : null;
  }
}

/** The newest decisions, read-only: Audit Trail is where one is opened. */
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
