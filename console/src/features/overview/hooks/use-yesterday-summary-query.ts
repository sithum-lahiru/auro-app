import { useGetSummary } from "../../../shared/api/client";
import { yesterdaySpan } from "../utils/summary-spans";
import { keepWithinDay } from "./keep-within-day";

/**
 * The summary for yesterday, from its local midnight to the time of day
 * today's span ends, so the change compares spans that end at the same time
 * of day. Focus doesn't refetch it, and the last span's answer stays until the
 * new one arrives within the same day, as for today's.
 */
export function useYesterdaySummaryQuery(clock: Date) {
  const span = yesterdaySpan(clock);
  return useGetSummary(span, {
    query: {
      refetchOnWindowFocus: false,
      placeholderData: keepWithinDay(span.from),
      select: (response) => response.data,
    },
  });
}
