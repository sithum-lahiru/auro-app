import { Who } from "../../../shared/components/domain/Who";
import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import { Button, type TableColumn } from "../../../shared/components/ui";
import { formatTime, refName } from "../../../shared/utils/format";
import type { ApprovalStatus, ApprovalSummary, DecisionChoice } from "../services/approval-types";
import { askedLabel } from "../utils/asked";

export type ApprovalTableProps = {
  approvals: ApprovalSummary[];
  /** The status the list is filtered to, which decides what the last column shows. */
  status: ApprovalStatus;
  /**
   * Given only when the person may decide these rows. Each row then has Approve
   * and Deny. Hiding them enforces nothing: the API refuses anyone else.
   */
  onDecide?: (approval: ApprovalSummary, choice: DecisionChoice) => void;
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

function renderCell(
  approval: ApprovalSummary,
  columnId: string,
  onDecide: ApprovalTableProps["onDecide"],
) {
  switch (columnId) {
    case "requested":
      return formatTime(approval.requestedAt);
    case "who":
      return <Who actor={approval.actor} onBehalfOf={approval.onBehalfOf} />;
    case "asked":
      return askedLabel(approval);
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
    case "actions":
      // data-decide lets the Section find the next row's Approve after a decision.
      return onDecide ? (
        <div className="flex gap-2">
          <Button data-decide="approve" onPress={() => onDecide(approval, "approve")}>
            Approve
          </Button>
          <Button variant="secondary" onPress={() => onDecide(approval, "deny")}>
            Deny
          </Button>
        </div>
      ) : null;
  }
}

/** The approvals with one status, a page at a time. */
export function ApprovalTable({ approvals, status, onDecide, ...paging }: ApprovalTableProps) {
  const columns: TableColumn[] = [
    { id: "requested", name: "Requested", isRowHeader: true },
    { id: "who", name: "Who" },
    { id: "asked", name: "Asked to" },
    { id: "rule", name: "Rule" },
    { id: "when", name: lastColumn[status] },
    ...(onDecide ? [{ id: "actions", name: "Actions" }] : []),
  ];
  return (
    <LoadMoreTable
      aria-label="Approvals"
      columns={columns}
      rows={approvals}
      rowKey={rowKey}
      renderCell={(approval, columnId) => renderCell(approval, columnId, onDecide)}
      {...paging}
    />
  );
}
