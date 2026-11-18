import {
  actionLabels,
  actionPrepositions,
  actionVerbs,
} from "../../../shared/constants/action-labels";
import { refName } from "../../../shared/utils/format";
import type { DecisionSummary } from "../services/decision-types";

/**
 * What a row's actor did, worded by its result, so a row never says an action
 * happened when it didn't. A block reads "Tried to export", a pending row
 * "Asked to write to". An observation reports what already happened, so even a
 * flagged one keeps the past tense.
 */
export function didWhat({
  kind,
  result,
  action,
  resource,
}: Pick<DecisionSummary, "kind" | "result" | "action" | "resource">): string {
  let verb = actionLabels[action];
  if (kind === "decision" && result === "deny") verb = `Tried to ${actionVerbs[action]}`;
  if (kind === "decision" && result === "pending") verb = `Asked to ${actionVerbs[action]}`;
  if (!resource) return verb;
  const preposition = actionPrepositions[action];
  return [verb, preposition, refName(resource)].filter(Boolean).join(" ");
}
