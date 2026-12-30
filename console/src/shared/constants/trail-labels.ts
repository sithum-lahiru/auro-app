import type { ChipTone } from "../components/ui";
import type { PolicyMode } from "../services/demo/policy-types";
import type { TrailEntry, TrailResult } from "../services/demo/trail-types";

export const trailResultLabels: Record<TrailResult, string> = {
  allowed: "Allowed",
  blocked: "Blocked",
  flagged: "Flagged",
  pending: "Sent for approval",
  changed: "Changed",
};

/** One colour each, so two results never look alike. The tabs have the same. */
export const trailResultTones: Record<TrailResult, ChipTone> = {
  allowed: "success",
  blocked: "danger",
  flagged: "warning",
  pending: "asked",
  changed: "info",
};

/** How a record reached Auro, named by what it is and never by vendor (ADR-009). */
export const trailEntryLabels: Record<TrailEntry, string> = {
  gateway: "Auro gateway",
  hook: "Live hook",
  connect: "Activity check",
  console: "Auro screens",
};

export const policyModeTones: Record<PolicyMode, "success" | "warning" | "neutral"> = {
  on: "success",
  record: "warning",
  off: "neutral",
};
