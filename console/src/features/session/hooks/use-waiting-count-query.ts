import { useGetSummary } from "../../../shared/api/client";

/**
 * How many approvals are waiting, from the summary with no range. `/summary`
 * refuses an approver, so the caller enables it only for a role that can read
 * it. A failed first load leaves `data` undefined, and the sidebar shows no
 * count. A failed refresh keeps the last count, so a blip on window focus
 * doesn't blank a number that was right a moment ago.
 */
export function useWaitingCountQuery(enabled: boolean) {
  return useGetSummary(undefined, {
    query: { enabled, select: (response) => response.data.approvalsWaiting },
  });
}
