import { focusManager, onlineManager } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import type { DecisionsFilter, TimeRange } from "../utils/search-params";

const minute = 60_000;

const lengths: Record<TimeRange, number> = {
  "1h": 60 * minute,
  "24h": 24 * 60 * minute,
  "7d": 7 * 24 * 60 * minute,
};

/** The clock, rounded down to the minute, so one minute's readings share a query key. */
function readClock() {
  return Math.floor(Date.now() / minute) * minute;
}

/**
 * Where the chosen range starts, as the list's `from`. Undefined for the
 * default range, where the API's own 30 days apply.
 *
 * The clock is read on mount, when the range or a filter changes, and when
 * the tab regains focus or the network comes back. Each of those asks the
 * list again, and `to` is never sent, so a list asked from an old reading
 * would cover more than its range: 1 h picked at 09:00 and filtered at 09:45
 * would list 08:00 to 09:45 under "1 h". Between readings `from` stays put,
 * so every page of one list covers the same range.
 */
export function useRangeStart({ range, entryPoint, result }: DecisionsFilter) {
  const key = `${range}|${entryPoint}|${result}`;
  const [reading, setReading] = useState(() => ({ key, at: readClock() }));

  // A new range or filter takes a new reading in the same render, so the new
  // list is never asked from the old reading.
  let at = reading.at;
  if (reading.key !== key) {
    at = readClock();
    setReading({ key, at });
  }

  useEffect(() => {
    const retake = (back: boolean) => {
      if (!back) return;
      const now = readClock();
      setReading((last) => (last.at === now ? last : { ...last, at: now }));
    };
    const unsubscribeFocus = focusManager.subscribe(retake);
    const unsubscribeOnline = onlineManager.subscribe(retake);
    return () => {
      unsubscribeFocus();
      unsubscribeOnline();
    };
  }, []);

  return range ? new Date(at - lengths[range]).toISOString() : undefined;
}
