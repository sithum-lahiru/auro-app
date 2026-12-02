import { useEffect, useRef, useState } from "react";
import { ApprovalPanel } from "../../../shared/components/domain/ApprovalPanel";
import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { DetailPanel, Spinner } from "../../../shared/components/ui";
import { useMinute } from "../../../shared/hooks/use-minute";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { useApprovalsListQuery } from "../hooks/use-approvals-list-query";
import { ApprovalTab } from "../utils/search-params";
import { ApprovalTable } from "../views/ApprovalTable";

// Each tab's empty state (design.md, decision 4).
const empty: Record<ApprovalTab, { title: string; description: string }> = {
  waiting: { title: "No pending approvals", description: "Nothing is waiting for an approver." },
  decided: {
    title: "No decided approvals",
    description: "None has been approved, denied, expired or cancelled yet.",
  },
  all: { title: "No approvals", description: "Nothing has asked for approval yet." },
};

export type ApprovalInboxSectionProps = {
  tab?: ApprovalTab;
  /** The open approval's id, from the URL. */
  selectedId?: string;
  onOpen: (id: string) => void;
  /** Drops the open approval from the URL. */
  onClose: () => void;
  /** Drops it after a decision, replacing the history entry, so Back never reopens it (design.md, decision 9). */
  onDecided: () => void;
};

/**
 * The approvals list, with the open approval in a panel beside it, where an
 * admin or approver decides it. The panel holds the deciding; this Section
 * finds the open approval, keeps it, and moves focus once it's decided.
 */
export function ApprovalInboxSection({
  tab = ApprovalTab.waiting,
  selectedId,
  onOpen,
  onClose,
  onDecided,
}: ApprovalInboxSectionProps) {
  const query = useApprovalsListQuery(tab);
  const now = useMinute();
  const listRef = useRef<HTMLDivElement>(null);
  const emptyTitleRef = useRef<HTMLHeadingElement>(null);
  // The open approval: the first copy found among the rows, kept in the panel
  // until the selection changes, whatever happens to the row. A decision, a
  // 409 or 404, or a refetch after it was decided elsewhere can take it out of
  // the list, or, on All and Decided, bring it back with another status. Either
  // way the panel, and the note in it, stay as they were. Only an id never
  // found gets the not-found state (design.md, decision 5).
  const foundIndex = selectedId
    ? (query.data?.findIndex((row) => row.id === selectedId) ?? -1)
    : -1;
  const found = foundIndex >= 0 ? query.data?.[foundIndex] : undefined;
  const [kept, setKept] = useState<ApprovalSummary | undefined>();
  // Where the kept row last was, so focus can go to the row now there once it's decided.
  const keptIndex = useRef(0);
  useEffect(() => {
    if (found) {
      setKept((prev) => (prev?.id === found.id ? prev : found));
      keptIndex.current = foundIndex;
    } else if (!selectedId) setKept(undefined);
  }, [found, foundIndex, selectedId]);
  // Before the effect has kept a newly selected row, the found copy stands in.
  const shown = kept?.id === selectedId ? kept : found;
  // Set when the panel closes after a decision. Its row has gone by then, so
  // focus moves to the row now at its index, or the last row, or the empty
  // state's title (design.md, decision 9).
  const focusAt = useRef<number | null>(null);
  useEffect(() => {
    const index = focusAt.current;
    if (selectedId || index === null) return;
    // After the panel's own focus restore, which runs as it unmounts.
    const frame = requestAnimationFrame(() => {
      focusAt.current = null;
      const rows = listRef.current?.querySelectorAll<HTMLElement>('tbody [role="row"]');
      const target = rows?.length ? rows[Math.min(index, rows.length - 1)] : undefined;
      (target ?? emptyTitleRef.current)?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [selectedId]);
  const onPanelDecided = () => {
    focusAt.current = keptIndex.current;
    onDecided();
  };

  // The open approval sits beside the list, as on /decisions, and sticks to the
  // top so it stays in view beside a row far down.
  return (
    <div className="flex items-start gap-6">
      <div className="flex min-w-0 flex-1 flex-col">{renderList()}</div>
      {renderPanel()}
    </div>
  );

  function renderPanel() {
    // An id can only be looked for once the list has loaded.
    if (!selectedId || query.data === undefined) return null;
    return (
      <div className="sticky top-8 w-96 shrink-0">
        {shown ? (
          <ApprovalPanel
            key={shown.id}
            approval={shown}
            onClose={onClose}
            onDecided={onPanelDecided}
          />
        ) : (
          <DetailPanel title="Approval" itemKey={selectedId} onClose={onClose}>
            <p className="text-sm text-ink">
              This approval isn't in this list. It may be on a later page, or on another tab.
            </p>
          </DetailPanel>
        )}
      </div>
    );
  }

  function renderList() {
    if (query.isPending) {
      return <Spinner label="Loading approvals" className="self-center" />;
    }
    // A failed Load more or background refresh keeps the rows already loaded.
    if (query.isError && query.data === undefined) {
      return (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          onRetry={() => query.refetch()}
        />
      );
    }
    if (query.data.length === 0) {
      // Focus lands on the title when a decision empties the list.
      return <EmptyState {...empty[tab]} titleRef={emptyTitleRef} />;
    }
    return (
      <div ref={listRef} className="flex min-w-0 flex-col">
        <ApprovalTable
          approvals={query.data}
          selectedId={selectedId}
          onOpen={onOpen}
          now={now}
          hasMore={query.hasNextPage}
          isLoadingMore={query.isFetchingNextPage}
          onLoadMore={() => query.fetchNextPage()}
          loadMoreError={
            query.isFetchNextPageError
              ? (problemOf(query.error)?.title ?? "The next page didn't load.")
              : undefined
          }
        />
      </div>
    );
  }
}
