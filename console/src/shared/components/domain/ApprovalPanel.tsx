import { useState } from "react";
import { useDecideApprovalMutation } from "../../hooks/use-decide-approval-mutation";
import { useIdentificationQuery } from "../../hooks/use-identification-query";
import { useMeQuery } from "../../hooks/use-me-query";
import { useMinute } from "../../hooks/use-minute";
import { problemOf, statusOf } from "../../services/api-error";
import type { ApprovalSummary } from "../../services/approval-types";
import { isSessionEnded } from "../../services/query-client";
import { askedLabel } from "../../utils/asked";
import { DetailPanel } from "../ui";
import { ApprovalDecideView } from "./ApprovalDecideView";
import { ApprovalPanelView } from "./ApprovalPanelView";
import { ApprovalStatusChip } from "./ApprovalStatusChip";

export type ApprovalPanelProps = {
  /** From the host's own list. Once the host has found it, it keeps passing this copy until it drops the selection, whatever takes the row out of the list. */
  approval: ApprovalSummary;
  /** Close or Escape, with nothing decided. The host drops its selection. */
  onClose: () => void;
  /** A decision went through, or the panel was closed after a 409 or 404 showed the row was stale. The lists have refreshed by then, so the row may already have left them, and the host's kept copy covers that. The host drops its selection and moves focus. */
  onDecided: () => void;
};

/**
 * One approval, in the panel beside a list, for /approvals and AURO-39's
 * Overview, where an admin or approver decides it. It never closes itself: it
 * calls onClose or onDecided, and the host closes it. The host keys it by the
 * approval's id, so the note belongs to the approval it was typed for.
 */
export function ApprovalPanel({ approval, onClose, onDecided }: ApprovalPanelProps) {
  const { data: me } = useMeQuery();
  const now = useMinute();
  const roles = me?.roles ?? [];
  // Only admin and auditor can read the decision the identity line comes from.
  // Anyone else gets no line, and makes no request. A failure leaves it out too.
  const canReadDecisions = roles.some((role) => role === "admin" || role === "auditor");
  const identification = useIdentificationQuery(approval.pendingDecisionId, canReadDecisions);
  const decide = useDecideApprovalMutation();
  // The note's unsaved text is temporary UI (ADR-017), not URL state.
  const [note, setNote] = useState("");
  // A 409 or 404 means the approval was decided, or went, elsewhere. The
  // buttons go, the note and the Problem's title stay, and Close tells the host
  // as a decision would, so it moves focus (design.md, decision 6).
  const refused = decide.isError ? statusOf(decide.error) : undefined;
  const stale = refused === 409 || refused === 404;
  // Hiding the buttons enforces nothing: the API refuses anyone else. It checks
  // the role before the pool, and canDecide is only the pool, so both count. The
  // clock covers a panel left open past the expiry, since canDecide is from the
  // last poll (decision 1). A decision in flight keeps its buttons, whatever the
  // clock says, so the pressed one keeps focus (decision 4).
  const canDecide =
    decide.isPending ||
    (approval.status === "pending" &&
      roles.some((role) => role === "admin" || role === "approver") &&
      approval.canDecide &&
      Date.parse(approval.expiresAt) > now);

  const close = () => {
    // Held open while a decision is in flight, so its answer has somewhere to show.
    // Close shows disabled then, and this still ignores Escape.
    if (decide.isPending) return;
    if (stale) onDecided();
    else onClose();
  };

  return (
    <DetailPanel
      title={askedLabel(approval)}
      badge={<ApprovalStatusChip status={approval.status} />}
      itemKey={approval.id}
      onClose={close}
      isCloseDisabled={decide.isPending}
    >
      <div className="flex flex-col gap-4">
        <ApprovalPanelView approval={approval} identification={identification.data} now={now} />
        <ApprovalDecideView
          canDecide={canDecide}
          stale={stale}
          note={note}
          onNoteChange={setNote}
          onDecide={(choice) =>
            decide.mutate({ approval, choice, note }, { onSuccess: () => onDecided() })
          }
          pendingChoice={decide.isPending ? decide.variables?.choice : undefined}
          sessionEnded={decide.isError && isSessionEnded(decide.error)}
          problem={
            decide.isError
              ? (problemOf(decide.error)?.title ?? "The decision didn't go through. Try again.")
              : undefined
          }
        />
      </div>
    </DetailPanel>
  );
}
