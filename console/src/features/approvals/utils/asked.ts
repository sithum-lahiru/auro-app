import { refName } from "../../../shared/utils/format";
import { askedActionLabels } from "../constants/labels";
import type { ApprovalSummary } from "../services/approval-types";

/** What the actor asked to do, such as "Export Tenant arrears". */
export function askedLabel(approval: ApprovalSummary) {
  return approval.resource
    ? `${askedActionLabels[approval.action]} ${refName(approval.resource)}`
    : askedActionLabels[approval.action];
}
