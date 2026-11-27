/** A range the summary counts over, as the API takes it: `[from, to)`. */
export type SummarySpan = { from: string; to: string };

/** The start of the minute after `clock`'s, in local time. */
export function nextMinute(clock: Date) {
  return new Date(
    clock.getFullYear(),
    clock.getMonth(),
    clock.getDate(),
    clock.getHours(),
    clock.getMinutes() + 1,
  );
}

/**
 * Today, from local midnight to the start of the next minute. The day is
 * `clock`'s, not the end's, so at 23:59:30 today still runs to the next
 * midnight rather than starting there. Rounding up counts a call made earlier
 * in this minute, and keeps the end after the start just after midnight.
 */
export function todaySpan(clock: Date): SummarySpan {
  const from = new Date(clock.getFullYear(), clock.getMonth(), clock.getDate());
  return { from: from.toISOString(), to: nextMinute(clock).toISOString() };
}

/**
 * Yesterday, from its local midnight to the same time of day as today's end.
 * Both are built from calendar dates, not by subtracting 24 hours, so a
 * daylight-saving day still runs midnight to midnight.
 */
export function yesterdaySpan(clock: Date): SummarySpan {
  const from = new Date(clock.getFullYear(), clock.getMonth(), clock.getDate() - 1);
  const end = nextMinute(clock);
  const to = new Date(
    end.getFullYear(),
    end.getMonth(),
    end.getDate() - 1,
    end.getHours(),
    end.getMinutes(),
  );
  return { from: from.toISOString(), to: to.toISOString() };
}
