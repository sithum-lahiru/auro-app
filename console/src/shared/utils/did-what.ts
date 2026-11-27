import { actionLabels, actionPrepositions, actionVerbs } from "../constants/action-labels";
import type { Action, DecisionKind, ResourceRef, Result } from "../services/ref-types";
import { refName } from "./format";

/** The parts of a decision row its wording needs. */
export type DidWhatRow = {
  kind: DecisionKind;
  result: Result;
  action: Action;
  resource?: ResourceRef;
};

/**
 * What a row's actor did, worded by its result, so a row never says an action
 * happened when it didn't. A block reads "Tried to export", a pending row
 * "Asked to write to". An observation reports what already happened, so even a
 * flagged one keeps the past tense.
 */
export function didWhat({ kind, result, action, resource }: DidWhatRow): string {
  let verb = actionLabels[action];
  if (kind === "decision" && result === "deny") verb = `Tried to ${actionVerbs[action]}`;
  if (kind === "decision" && result === "pending") verb = `Asked to ${actionVerbs[action]}`;
  if (!resource) return verb;
  const preposition = actionPrepositions[action];
  return [verb, preposition, refName(resource)].filter(Boolean).join(" ");
}
