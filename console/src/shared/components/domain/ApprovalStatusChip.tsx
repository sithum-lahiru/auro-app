import { approvalStatusLabels } from "../../constants/approval-labels";
import type { ApprovalStatus } from "../../services/approval-types";
import { Chip, type ChipTone } from "../ui";

// A pending approval is the one that needs someone, so it takes the warning
// tint. The tone only repeats the text, which always names the status.
const tones: Record<ApprovalStatus, ChipTone> = {
  pending: "warning",
  approved: "success",
  denied: "danger",
  expired: "neutral",
  cancelled: "neutral",
};

export type ApprovalStatusChipProps = { status: ApprovalStatus };

/** An approval's status in words, such as "Needs approval", for the table and the panel. */
export function ApprovalStatusChip({ status }: ApprovalStatusChipProps) {
  return <Chip tone={tones[status]}>{approvalStatusLabels[status]}</Chip>;
}
