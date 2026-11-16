import type { ChipTone } from "../../../shared/components/ui";
import type { DecisionKind, Result } from "../services/decision-types";

export type ResultLabel = { label: string; tone: ChipTone };

/**
 * What a row's result reads as. A decision stops or lets something through; an
 * observation only reports what already happened, so its deny reads Flagged.
 * A pending row is never superseded, so "Sent for approval" stays true after
 * the approval is decided.
 */
export function resultLabel(kind: DecisionKind, result: Result): ResultLabel {
  if (kind === "observation") {
    return result === "deny"
      ? { label: "Flagged", tone: "warning" }
      : { label: "No issue", tone: "neutral" };
  }
  switch (result) {
    case "allow":
      return { label: "Allowed", tone: "success" };
    case "deny":
      return { label: "Blocked", tone: "danger" };
    case "pending":
      return { label: "Sent for approval", tone: "warning" };
  }
}
