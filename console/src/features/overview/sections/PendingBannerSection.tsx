import { type RefObject, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ApprovalPanel } from "../../../shared/components/domain/ApprovalPanel";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { DetailPanel } from "../../../shared/components/ui";
import { useMinute } from "../../../shared/hooks/use-minute";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { usePendingApprovalsQuery } from "../hooks/use-pending-approvals-query";
import { PendingBanner } from "../views/PendingBanner";

export type PendingBannerSectionProps = {
  /** The open approval's id, from the URL. */
  selectedId?: string;
  onOpen: (id: string) => void;
  /** Drops the open approval from the URL. */
  onClose: () => void;
  /** Drops it after a decision, replacing the history entry (design.md, decision 3). */
  onDecided: () => void;
  /** Where the Container puts the panel, beside the Overview. */
  panelSlot: HTMLElement | null;
  /** The page's heading, for focus when a decision leaves nothing pending. */
  headingRef: RefObject<HTMLHeadingElement | null>;
};

/**
 * The oldest pending approval as a banner, and the open approval in AURO-40's
 * panel beside the Overview. The panel holds the deciding; this Section finds
 * the open approval among the pending rows, keeps it, and moves focus once
 * it's decided. With none pending there's no banner, and while the list loads
 * there's nothing, so the grid doesn't jump.
 */
export function PendingBannerSection({
  selectedId,
  onOpen,
  onClose,
  onDecided,
  panelSlot,
  headingRef,
}: PendingBannerSectionProps) {
  const query = usePendingApprovalsQuery();
  const now = useMinute();
  const reviewRef = useRef<HTMLButtonElement>(null);
  // Every page is in once there's no next one (decision 2).
  const rows = query.hasNextPage ? undefined : query.data;
  // The open approval: the first copy found among the rows, kept in the panel
  // until the selection changes, whatever happens to the row. A decision
  // refreshes the list before onDecided, which takes the row out, and the
  // panel must still show its answer. Only an id never found gets the
  // not-found panel.
  const found = selectedId ? rows?.find((row) => row.id === selectedId) : undefined;
  const [kept, setKept] = useState<ApprovalSummary | undefined>();
  if (found && kept?.id !== found.id) setKept(found);
  if (!selectedId && kept) setKept(undefined);
  const shown = kept?.id === selectedId ? kept : found;

  // Set when the panel closes after a decision. Focus goes to the banner's
  // Review, now for the next oldest, or to the page's heading with none left.
  const focusAfterDecision = useRef(false);
  useEffect(() => {
    if (selectedId || !focusAfterDecision.current) return;
    // After the panel's own focus restore, which runs as it unmounts.
    const frame = requestAnimationFrame(() => {
      focusAfterDecision.current = false;
      (reviewRef.current ?? headingRef.current)?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [selectedId, headingRef]);
  const onPanelDecided = () => {
    focusAfterDecision.current = true;
    onDecided();
  };

  const oldest = rows?.at(-1);
  return (
    <>
      {renderBanner()}
      {panelSlot ? createPortal(renderPanel(), panelSlot) : null}
    </>
  );

  function renderBanner() {
    // A first load that failed, or a later page that failed and left
    // hasNextPage true, so there's no oldest yet, as /approvals says for its
    // Load more. A failed refresh keeps the banner already shown.
    // While Try again asks for the page again, there's nothing, as on a first load.
    const nextPageFailed = query.isFetchNextPageError && !query.isFetchingNextPage;
    if ((query.isError && query.data === undefined) || nextPageFailed) {
      return (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          onRetry={() => (nextPageFailed ? query.fetchNextPage() : query.refetch())}
        />
      );
    }
    if (!oldest) return null;
    return (
      <PendingBanner
        approval={oldest}
        onReview={() => onOpen(oldest.id)}
        reviewRef={reviewRef}
        now={now}
      />
    );
  }

  function renderPanel() {
    // An id can only be looked for once every page has loaded.
    if (!selectedId || rows === undefined) return null;
    if (shown) {
      return (
        <ApprovalPanel
          key={shown.id}
          approval={shown}
          onClose={onClose}
          onDecided={onPanelDecided}
        />
      );
    }
    return (
      <DetailPanel title="Approval" itemKey={selectedId} onClose={onClose}>
        <p className="text-sm text-ink">
          This approval isn't waiting for a decision. It may have been decided, or have expired.
        </p>
      </DetailPanel>
    );
  }
}
