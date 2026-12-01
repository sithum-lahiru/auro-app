import { ResultChip } from "../../../shared/components/domain/ResultChip";
import { Who } from "../../../shared/components/domain/Who";
import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import type { TableColumn } from "../../../shared/components/ui";
import { didWhat } from "../../../shared/utils/did-what";
import { formatRecent, formatTime } from "../../../shared/utils/format";
import { entryPointLabels } from "../constants/labels";
import type { DecisionSummary } from "../services/decision-types";

const columns: TableColumn[] = [
  { id: "time", name: "Time", isRowHeader: true, noWrap: true },
  { id: "who", name: "Who" },
  { id: "did", name: "Did what" },
  { id: "entryPoint", name: "Entry point" },
  { id: "rule", name: "Rule" },
  { id: "result", name: "Result" },
];

export type DecisionTableProps = {
  decisions: DecisionSummary[];
  selectedId?: string;
  onOpen: (id: string) => void;
} & Pick<
  LoadMoreTableProps<DecisionSummary>,
  "hasMore" | "isLoadingMore" | "onLoadMore" | "loadMoreError"
>;

const rowKey = (decision: DecisionSummary) => decision.id;

function renderCell(decision: DecisionSummary, columnId: string) {
  switch (columnId) {
    case "time":
      // Today's rows read the time alone, as the prototype's screen 03 does, and the title gives the date.
      return (
        <time dateTime={decision.at} title={formatTime(decision.at)} className="font-mono">
          {formatRecent(decision.at)}
        </time>
      );
    case "who":
      return <Who actor={decision.actor} onBehalfOf={decision.onBehalfOf} />;
    case "did":
      return didWhat(decision);
    case "entryPoint":
      return entryPointLabels[decision.entryPoint];
    case "rule":
      return (
        <div className="flex flex-col">
          {decision.rule ? <span className="font-mono text-xs">{decision.rule.key}</span> : null}
          {/* Two lines at most: the panel shows the reason in full. */}
          <span className="line-clamp-2 text-ink-muted">{decision.reason}</span>
        </div>
      );
    case "result":
      return <ResultChip kind={decision.kind} result={decision.result} />;
  }
}

/** The decision list, a page at a time. */
export function DecisionTable({ decisions, selectedId, onOpen, ...paging }: DecisionTableProps) {
  return (
    <LoadMoreTable
      aria-label="Decisions"
      columns={columns}
      rows={decisions}
      rowKey={rowKey}
      renderCell={renderCell}
      selectedKey={selectedId ?? null}
      onRowAction={onOpen}
      {...paging}
    />
  );
}
