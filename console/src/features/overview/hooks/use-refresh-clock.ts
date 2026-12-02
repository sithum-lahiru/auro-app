import { focusManager } from "@tanstack/react-query";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { useRefreshInterval } from "../../../shared/hooks/use-refresh-interval";
import { nextMinute } from "../utils/summary-spans";

/**
 * The clock reading the Overview's spans are built from. It's read on mount,
 * when TanStack's focus manager reports focus, the same `visibilitychange` the
 * other queries refetch on, at each refresh while the tab is visible and in
 * use, and once when refresh resumes after idle, so the tiles don't trail the
 * banner by a tick. A reading in the same minute keeps the last one, so the
 * spans don't change, and calls `onSameMinute` instead, because the summaries
 * don't refetch by themselves (AURO-192 design.md, decision 5).
 */
export function useRefreshClock(onSameMinute: () => void) {
  const [clock, setClock] = useState(() => new Date());
  const interval = useRefreshInterval();
  const read = useEffectEvent(() => {
    const now = new Date();
    if (nextMinute(now).getTime() === nextMinute(clock).getTime()) {
      onSameMinute();
    } else {
      setClock(now);
    }
  });
  useEffect(
    () =>
      focusManager.subscribe((focused) => {
        if (focused) {
          read();
        }
      }),
    [],
  );
  const wasIdle = useRef(interval === false);
  useEffect(() => {
    const resumed = wasIdle.current && interval !== false;
    wasIdle.current = interval === false;
    if (interval === false) return;
    if (resumed) read();
    // TanStack skips a hidden tab's refetch the same way.
    const timer = setInterval(() => {
      if (focusManager.isFocused()) read();
    }, interval);
    return () => clearInterval(timer);
  }, [interval]);
  return clock;
}
