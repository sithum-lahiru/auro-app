import { useSyncExternalStore } from "react";
import { refreshEvery } from "../constants/refresh";
import { isIdle, subscribe } from "../utils/activity";

/**
 * `refreshEvery`, or false while the page is idle. Polled hooks pass it to
 * `refetchInterval`, and TanStack already skips a hidden tab (design.md,
 * decision 1).
 */
export function useRefreshInterval() {
  const idle = useSyncExternalStore(subscribe, isIdle);
  return idle ? false : refreshEvery;
}

/**
 * `refetchInterval` for an infinite list: false once a second page is loaded,
 * since a refresh asks again for every page it has (design.md, decision 3).
 */
export function onePageOnly(interval: number | false) {
  return (query: { state: { data?: { pages: unknown[] } } }) =>
    (query.state.data?.pages.length ?? 0) > 1 ? false : interval;
}
