import { useGetSummary } from "../../../shared/api/client";
import { useRefreshInterval } from "../../../shared/hooks/use-refresh-interval";

/**
 * How many approvals are waiting, from the summary with no range. `/summary`
 * refuses an approver, so the caller enables it only for a role that can read
 * it. A failed first load leaves `data` undefined, and the sidebar shows no
 * count. A failed refresh keeps the last count, so a blip on window focus
 * doesn't blank a number that was right a moment ago. It refreshes while the
 * console is in use.
 */
export function useWaitingCountQuery(enabled: boolean) {
  const refetchInterval = useRefreshInterval();
  return useGetSummary(undefined, {
    query: {
      enabled,
      select: (response) => response.data.approvalsWaiting,
      refetchInterval,
      meta: { refresh: true },
    },
  });
}
