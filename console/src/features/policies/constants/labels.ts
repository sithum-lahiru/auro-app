import type { ChipTone } from "../../../shared/components/ui";
import type { Effect, PolicyStatus } from "../services/policy-types";

/**
 * A policy's status. "Not applied" rather than the mockup's "Available", so a
 * policy that isn't enforced doesn't read as protecting anything (design.md,
 * decision 8). The table never lists a retired policy, but a shared link can
 * open one.
 */
export const policyStatusLabels: Record<PolicyStatus, { label: string; tone: ChipTone }> = {
  active: { label: "Active", tone: "success" },
  not_applied: { label: "Not applied", tone: "neutral" },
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
