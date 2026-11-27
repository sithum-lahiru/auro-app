import { askedActionLabels } from "../constants/approval-labels";
import type { ApprovalSummary } from "../services/approval-types";
import { refName } from "./format";

/** What the actor asked to do, such as "Export Tenant arrears". */
export function askedLabel(approval: ApprovalSummary) {
  return approval.resource
    ? `${askedActionLabels[approval.action]} ${refName(approval.resource)}`
    : askedActionLabels[approval.action];
}
