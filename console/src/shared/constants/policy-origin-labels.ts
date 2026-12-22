import type { PolicyOrigin } from "../services/ref-types";

/** Where a policy came from, as the mockup names it, on the Overview. */
export const policyOriginLabels: Record<PolicyOrigin, string> = {
  auro_default: "Auro default",
  custom: "Custom",
};
