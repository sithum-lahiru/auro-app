import { actionPrepositions } from "../constants/action-labels";
import { askedActionLabels } from "../constants/approval-labels";
import type { ApprovalSummary } from "../services/approval-types";
import { refName } from "./format";

/**
 * What the actor asked to do, as an order (design.md, decision 3). A call reads
 * as the name of what it called, "Update a case", as the prototype's requests
 * do ("Create application"), or "Call" and its id when it has no name. Any
 * other action takes Did what's verb and the word between: "Write to Case
 * system", "Export Tenant arrears".
 */
export function askedLabel({ action, resource }: ApprovalSummary) {
  if (action === "call" && resource?.displayName) return resource.displayName;
  const verb = askedActionLabels[action];
  if (!resource) return verb;
  return [verb, actionPrepositions[action], refName(resource)].filter(Boolean).join(" ");
}

/**
 * Lowers the first letter only when the second is lower case, so "Update a
 * case" gives "update a case", and an acronym such as "SMS the tenant" keeps
 * its case.
 */
function lowerFirst(text: string) {
  return /^.\p{Ll}/u.test(text) ? text.charAt(0).toLowerCase() + text.slice(1) : text;
}

/** The banner's title, as the prototype's: "Applicant helper wants to update a case". */
export function askedSentence(approval: ApprovalSummary) {
  return `${refName(approval.actor)} wants to ${lowerFirst(askedLabel(approval))}`;
}
