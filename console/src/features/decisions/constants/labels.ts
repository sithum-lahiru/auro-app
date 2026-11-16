import type { EntryPoint } from "../services/decision-types";

/**
 * Where a row came from, named by what it is. Later hooks from other platforms
 * share these values, so no label names a vendor (ADR-009).
 */
export const entryPointLabels: Record<EntryPoint, string> = {
  gateway: "Auro gateway",
  hook: "Live hook",
  connect: "Activity check",
};
