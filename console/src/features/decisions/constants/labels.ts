import type { EntryPoint } from "../services/decision-types";
import type { TimeRange } from "../utils/search-params";

/**
 * Where a row came from, named by what it is. Later hooks from other platforms
 * share these values, so no label names a vendor (ADR-009).
 */
export const entryPointLabels: Record<EntryPoint, string> = {
  gateway: "Auro gateway",
  hook: "Live hook",
  connect: "Activity check",
};

/** The default range's id in the range control. It never reaches the URL. */
export const defaultRange = "30d";

/** The ranges as the range control draws them, shortest first. */
export const rangeOptions: { id: TimeRange | typeof defaultRange; label: string }[] = [
  { id: "1h", label: "1 h" },
  { id: "24h", label: "24 h" },
  { id: "7d", label: "7 d" },
  { id: defaultRange, label: "30 d" },
];

/** A range in a sentence, after "the last". */
export const rangeSpans: Record<TimeRange | typeof defaultRange, string> = {
  "1h": "hour",
  "24h": "24 hours",
  "7d": "7 days",
  "30d": "30 days",
};
