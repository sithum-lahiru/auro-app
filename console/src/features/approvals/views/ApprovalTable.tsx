import { Who } from "../../../shared/components/domain/Who";
import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import type { TableColumn } from "../../../shared/components/ui";
import { formatTime, refName } from "../../../shared/utils/format";
import { askedActionLabels } from "../constants/labels";
import type { ApprovalStatus, ApprovalSummary } from "../services/approval-types";

export type ApprovalTableProps = {
  approvals: ApprovalSummary[];
  /** The status the list is filtered to, which decides what the last column shows. */
  status: ApprovalStatus;
} & Pick<
  LoadMoreTableProps<ApprovalSummary>,
  "hasMore" | "isLoadingMore" | "onLoadMore" | "loadMoreError"
>;

// A pending approval shows when it will expire, and an expired one when it did.
// The rest were decided or cancelled, so they show when, and by whom.
const lastColumn: Record<ApprovalStatus, string> = {
  pending: "Expires",
  expired: "Expired",
  approved: "Decided",
  denied: "Decided",
  cancelled: "Decided",
};

const rowKey = (approval: ApprovalSummary) => approval.id;

function renderCell(approval: ApprovalSummary, columnId: string) {
  switch (columnId) {
    case "requested":
      return formatTime(approval.requestedAt);
    case "who":
      return <Who actor={approval.actor} onBehalfOf={approval.onBehalfOf} />;
    case "asked":
      return approval.resource
        ? `${askedActionLabels[approval.action]} ${refName(approval.resource)}`
        : askedActionLabels[approval.action];
    case "rule":
      return approval.rule ? (
        <div className="flex flex-col">
          <span className="font-mono text-xs">{approval.rule.key}</span>
          {approval.rule.description ? (
            <span className="text-ink-muted">{approval.rule.description}</span>
          ) : null}
        </div>
      ) : null;
    case "when":
      if (approval.status === "pending" || approval.status === "expired") {
        return formatTime(approval.expiresAt);
      }
      if (!approval.decidedAt) return null;
      return approval.decidedBy
        ? `${formatTime(approval.decidedAt)} by ${refName(approval.decidedBy)}`
        : formatTime(approval.decidedAt);
  }
}

/** The approvals with one status, a page at a time. */
export function ApprovalTable({ approvals, status, ...paging }: ApprovalTableProps) {
  const columns: TableColumn[] = [
    { id: "requested", name: "Requested", isRowHeader: true },
    { id: "who", name: "Who" },
    { id: "asked", name: "Asked to" },
    { id: "rule", name: "Rule" },
    { id: "when", name: lastColumn[status] },
  ];
  return (
    <LoadMoreTable
      aria-label="Approvals"
      columns={columns}
      rows={approvals}
      rowKey={rowKey}
      renderCell={renderCell}
      {...paging}
    />
  );
}
