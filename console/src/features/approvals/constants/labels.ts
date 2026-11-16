import type { Action } from "../../../shared/services/ref-types";
import type { ApprovalStatus } from "../services/approval-types";

export const approvalStatusLabels: Record<ApprovalStatus, string> = {
  pending: "Pending",
  approved: "Approved",
  denied: "Denied",
  expired: "Expired",
  cancelled: "Cancelled",
};

/**
 * What an actor asked to do, as an order, since it only happens if the approval
 * is granted and the actor retries. Decisions say what was done (actionLabels).
 */
export const askedActionLabels: Record<Action, string> = {
  invoke: "Invoke",
  read: "Read",
  write: "Write",
  call: "Call",
  export: "Export",
};
