import type { ApprovalStatus, Identification } from "../services/approval-types";
import type { Action } from "../services/ref-types";

export const approvalStatusLabels: Record<ApprovalStatus, string> = {
  pending: "Needs approval",
  approved: "Approved",
  denied: "Denied",
  expired: "Expired",
  cancelled: "Cancelled",
};

/**
 * The panel's identity line, by how the pending decision identified its actor:
 * a token the gateway checked, an identity the calling app named, or one seen
 * in an activity record. Neutral, so no label names a vendor (ADR-009).
 */
export const identificationLabels: Record<Identification, string> = {
  signed: "Identity verified · signed token",
  asserted: "Identity asserted by the calling app",
  observed: "Identity observed",
};

/**
 * What an actor asked to do, as an order, since it only happens if the approval
 * is granted and the actor retries. Decisions word it by result (didWhat).
 */
export const askedActionLabels: Record<Action, string> = {
  invoke: "Invoke",
  read: "Read",
  write: "Write",
  call: "Call",
  export: "Export",
};
