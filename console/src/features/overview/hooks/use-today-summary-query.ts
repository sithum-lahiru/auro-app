import { useGetSummary } from "../../../shared/api/client";
import { todaySpan } from "../utils/summary-spans";
import { keepWithinDay } from "./keep-within-day";

/**
 * The summary for today, up to the start of the minute after `clock`. Focus
 * doesn't refetch it: the Section takes a new `clock` on focus and on each
 * refresh, and refetching the old span too would ask for one nobody sees
 * (design.md, decision 1). A new `clock` is a new key, so the last span's
 * numbers stay on screen until the new ones answer, rather than a spinner,
 * but only within the same day.
 */
export function useTodaySummaryQuery(clock: Date) {
  const span = todaySpan(clock);
  return useGetSummary(span, {
    query: {
      refetchOnWindowFocus: false,
      placeholderData: keepWithinDay(span.from),
      select: (response) => response.data,
    },
  });
}
