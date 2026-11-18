import { Who } from "../../../shared/components/domain/Who";
import { SessionEnded } from "../../../shared/components/layout/SessionEnded";
import { Button, Dialog, TextArea } from "../../../shared/components/ui";
import type { ApprovalSummary, DecisionChoice } from "../services/approval-types";
import { askedLabel } from "../utils/asked";

export const noteMaxLength = 500;

export type DecideDialogProps = {
  approval: ApprovalSummary;
  choice: DecisionChoice;
  note: string;
  onNoteChange: (note: string) => void;
  onConfirm: () => void;
  onClose: () => void;
  isPending: boolean;
  /** Why the API refused, as the Problem's title. */
  problem?: string;
  sessionEnded?: boolean;
};

const copy: Record<DecisionChoice, { title: string; confirm: string }> = {
  approve: { title: "Approve this request?", confirm: "Approve" },
  deny: { title: "Deny this request?", confirm: "Deny" },
};

/** Confirms one decision, with an optional note. The Section holds the note. */
export function DecideDialog({
  approval,
  choice,
  note,
  onNoteChange,
  onConfirm,
  onClose,
  isPending,
  problem,
  sessionEnded,
}: DecideDialogProps) {
  return (
    <Dialog title={copy[choice].title} isOpen onClose={onClose}>
      <div className="flex flex-col gap-1 text-sm text-ink">
        <Who actor={approval.actor} onBehalfOf={approval.onBehalfOf} />
        <span>{askedLabel(approval)}</span>
      </div>
      <TextArea
        label="Note (optional)"
        description={`Up to ${noteMaxLength} characters.`}
        value={note}
        onChange={onNoteChange}
        maxLength={noteMaxLength}
      />
      {sessionEnded ? (
        <SessionEnded />
      ) : problem ? (
        <p role="alert" className="text-sm text-danger-text">
          {problem}
        </p>
      ) : null}
      <div className="flex justify-end gap-2">
        <Button variant="secondary" onPress={onClose} isDisabled={isPending}>
          Cancel
        </Button>
        <Button
          variant={choice === "approve" ? "primary" : "danger"}
          onPress={onConfirm}
          isDisabled={isPending}
        >
          {copy[choice].confirm}
        </Button>
      </div>
    </Dialog>
  );
}
