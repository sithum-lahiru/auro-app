import type { ChipTone } from "../../../shared/components/ui";
import type { Effect, PolicyOrigin, PolicyStatus } from "../services/policy-types";

/**
 * A policy's status, as the prototype words it. "Off" is an Auro policy the
 * client hasn't applied. The page never lists a retired policy, but a shared
 * link can open one.
 */
export const policyStatusLabels: Record<PolicyStatus, { label: string; tone: ChipTone }> = {
  active: { label: "On", tone: "success" },
  not_applied: { label: "Off", tone: "neutral" },
  retired: { label: "Retired", tone: "neutral" },
};

/**
 * A rule's effect, as the panel's chip reads it (design.md, decision 5). The
 * chip's text says it; the tone only repeats it.
 */
export const effectLabels: Record<Effect, { label: string; tone: ChipTone }> = {
  allow: { label: "Allows", tone: "success" },
  deny: { label: "Blocks", tone: "danger" },
  require_approval: { label: "Needs approval", tone: "warning" },
  route: { label: "Reroutes", tone: "neutral" },
  redact: { label: "Redacts", tone: "neutral" },
};

/** Where a policy came from, as this page's prototype names it. */
export const policySourceLabels: Record<PolicyOrigin, string> = {
  auro_default: "Auro library",
  custom: "Your own",
};
