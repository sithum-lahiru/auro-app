import { uuidOf } from "../../../shared/utils/search-params";

/** The view state of /overview: the approval open in the panel, if any. */
export type OverviewSearch = { approval?: string };

/** Keeps an approval id that's a UUID, and drops anything else (ADR-017). */
export function validateOverviewSearch(raw: Record<string, unknown>): OverviewSearch {
  const approval = uuidOf(raw.approval);
  return approval ? { approval } : {};
}
