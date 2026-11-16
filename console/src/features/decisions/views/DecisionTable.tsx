import { Who } from "../../../shared/components/domain/Who";
import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import type { TableColumn } from "../../../shared/components/ui";
import { actionLabels } from "../../../shared/constants/action-labels";
import { formatTime, refName } from "../../../shared/utils/format";
import { entryPointLabels } from "../constants/labels";
import type { DecisionSummary } from "../services/decision-types";
import { ResultChip } from "./ResultChip";

const columns: TableColumn[] = [
  { id: "time", name: "Time", isRowHeader: true },
  { id: "source", name: "Source" },
  { id: "who", name: "Who" },
  { id: "did", name: "Did what" },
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
      return formatTime(decision.at);
    case "source":
      return entryPointLabels[decision.entryPoint];
    case "who":
      return <Who actor={decision.actor} onBehalfOf={decision.onBehalfOf} />;
    case "did":
      return decision.resource
        ? `${actionLabels[decision.action]} ${refName(decision.resource)}`
        : actionLabels[decision.action];
    case "rule":
      return (
        <div className="flex flex-col">
          {decision.rule ? <span className="font-mono text-xs">{decision.rule.key}</span> : null}
          <span className="text-ink-muted">{decision.reason}</span>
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
