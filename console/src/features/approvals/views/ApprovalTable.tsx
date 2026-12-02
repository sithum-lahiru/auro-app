import { ApprovalStatusChip } from "../../../shared/components/domain/ApprovalStatusChip";
import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import type { TableColumn } from "../../../shared/components/ui";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { askedLabel } from "../../../shared/utils/asked";
import { formatSpan, formatTime, refName } from "../../../shared/utils/format";

export type ApprovalTableProps = {
  approvals: ApprovalSummary[];
  /** The open approval's id. Its row is marked as selected. */
  selectedId?: string;
  /** Opens a row. Without it, the rows can't be selected. */
  onOpen?: (id: string) => void;
  /** The clock reading a pending row's Waiting counts to. The clock now, without it. */
  now?: number;
} & Pick<
  LoadMoreTableProps<ApprovalSummary>,
  "hasMore" | "isLoadingMore" | "onLoadMore" | "loadMoreError"
>;

// The mockup's columns. Who decided, when it expires, and deciding are in the panel.
const columns: TableColumn[] = [
  { id: "who", name: "Who", isRowHeader: true },
  { id: "request", name: "Request" },
  { id: "status", name: "Status" },
  { id: "waiting", name: "Waiting" },
];

const rowKey = (approval: ApprovalSummary) => approval.id;

/** The mockup's mark for an agent, before its name. Decoration only, so screen readers skip it. */
function AgentIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="15"
      height="15"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0 text-ink-muted"
    >
      <rect x="4" y="7" width="16" height="12" rx="3" />
      <path d="M12 3v4M9 13h.01M15 13h.01" />
    </svg>
  );
}

/**
 * Where an approval stopped waiting, and the word for it: its decision, or its
 * expiry, since the notifier marks an expired one without a `decidedAt`. A
 * cancelled one, or one decided with no `decidedAt`, has no end to count to.
 */
function closedAt({ status, decidedAt, expiresAt }: ApprovalSummary) {
  if (status === "expired") return { at: expiresAt, word: "expired" };
  if ((status === "approved" || status === "denied") && decidedAt) {
    return { at: decidedAt, word: "decided" };
  }
  return undefined;
}

/**
 * How long the approval waited, the same on every tab (design.md, decision 4):
 * to now while it's pending, and to its end once it's closed, or "—" with none.
 * The title gives when it was asked, and when it closed.
 */
function Waited({ approval, now }: { approval: ApprovalSummary; now?: number }) {
  const { status, requestedAt } = approval;
  const asked = `Asked ${formatTime(requestedAt)}`;
  const style = "font-mono text-ink-muted";
  if (status === "pending") {
    return (
      <time dateTime={requestedAt} title={asked} className={style}>
        {formatSpan(requestedAt, undefined, now)}
      </time>
    );
  }
  const closed = closedAt(approval);
  if (!closed) {
    return (
      <span title={asked} className={style}>
        —
      </span>
    );
  }
  return (
    <time
      dateTime={requestedAt}
      title={`${asked} · ${closed.word} ${formatTime(closed.at)}`}
      className={style}
    >
      {formatSpan(requestedAt, closed.at)}
    </time>
  );
}

function renderCell(approval: ApprovalSummary, columnId: string, now?: number) {
  switch (columnId) {
    case "who":
      // The mockup puts the person acted for on a line of its own. The space
      // between the two keeps them apart when the row is read as one name.
      return (
        <div className="flex flex-col">
          <span className="flex items-center gap-2">
            {approval.actor.type === "agent" || approval.actor.type === "vendor_agent" ? (
              <AgentIcon />
            ) : null}
            {refName(approval.actor)}
          </span>{" "}
          {approval.onBehalfOf ? (
            <span className="text-xs text-ink-muted">for {refName(approval.onBehalfOf)}</span>
          ) : null}
        </div>
      );
    case "request":
      return askedLabel(approval);
    case "status":
      return <ApprovalStatusChip status={approval.status} />;
    case "waiting":
      return <Waited approval={approval} now={now} />;
  }
}

/** The approvals in the list, a page at a time. A row opens in the panel, where it's decided. */
export function ApprovalTable({
  approvals,
  selectedId,
  onOpen,
  now,
  ...paging
}: ApprovalTableProps) {
  return (
    <LoadMoreTable
      aria-label="Approvals"
      columns={columns}
      rows={approvals}
      rowKey={rowKey}
      renderCell={(approval, columnId) => renderCell(approval, columnId, now)}
      selectedKey={selectedId ?? null}
      onRowAction={onOpen}
      {...paging}
    />
  );
}
