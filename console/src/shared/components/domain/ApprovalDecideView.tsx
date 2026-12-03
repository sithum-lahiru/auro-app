import type { DecisionChoice } from "../../services/approval-types";
import { SessionEnded } from "../layout/SessionEnded";
import { Button, TextArea } from "../ui";

export const noteMaxLength = 500;

export type ApprovalDecideViewProps = {
  /** Whether the note and the two answers show: a pending approval, and a session that may decide it. */
  canDecide: boolean;
  /** The API said the approval was decided, or went, elsewhere: the answers go, and the note stays. */
  stale?: boolean;
  note: string;
  onNoteChange: (note: string) => void;
  onDecide: (choice: DecisionChoice) => void;
  /** The answer being saved, if one is. It shows pending, and the other answer disabled. */
  pendingChoice?: DecisionChoice;
  /** Why the API refused, as the Problem's title. */
  problem?: string;
  sessionEnded?: boolean;
};

/**
 * The panel's answer: an optional note, "Deny with reason" and Approve, and why
 * the last answer didn't go through. The field reads "Reason (optional)", as the
 * mockup pairs it with "Deny with reason", but not the mockup's "recorded in the
 * evidence log": the note is kept on the approval. A refusal shows even when the
 * buttons have gone. The note is read-only while an answer saves, since later
 * text wouldn't be sent, and once the buttons have gone.
 */
export function ApprovalDecideView({
  canDecide,
  stale,
  note,
  onNoteChange,
  onDecide,
  pendingChoice,
  problem,
  sessionEnded,
}: ApprovalDecideViewProps) {
  const message = sessionEnded ? (
    <SessionEnded />
  ) : problem ? (
    <p role="alert" className="text-sm text-danger-text">
      {problem}
    </p>
  ) : null;
  if (!canDecide) return message;
  return (
    <div className="flex flex-col gap-3">
      <TextArea
        label="Reason (optional)"
        description={`Up to ${noteMaxLength} characters.`}
        value={note}
        onChange={onNoteChange}
        maxLength={noteMaxLength}
        isReadOnly={pendingChoice !== undefined || stale}
      />
      {message}
      {stale ? null : (
        <div className="flex justify-end gap-2">
          <Button
            variant="secondary"
            onPress={() => onDecide("deny")}
            isPending={pendingChoice === "deny"}
            isDisabled={pendingChoice === "approve"}
          >
            Deny with reason
          </Button>
          <Button
            onPress={() => onDecide("approve")}
            isPending={pendingChoice === "approve"}
            isDisabled={pendingChoice === "deny"}
          >
            Approve
          </Button>
        </div>
      )}
    </div>
  );
}
