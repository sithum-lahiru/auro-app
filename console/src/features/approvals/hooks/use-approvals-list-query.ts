import { type InfiniteData, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import {
  getApprovalsListInfiniteQueryKey,
  useApprovalsListInfinite,
} from "../../../shared/api/client";
import type { ApprovalsListParams } from "../../../shared/api/model";
import { onePageOnly, useRefreshInterval } from "../../../shared/hooks/use-refresh-interval";
import { ApprovalStatus } from "../../../shared/services/approval-types";
import type { ApprovalTab } from "../utils/search-params";

// What each tab asks the API for (design.md, decision 3). Waiting sends no
// status, so the API lists pending ones, at the largest page, which the
// Waiting count reads too. Decided and All send `statuses`, never with
// `status`, which the API refuses.
const statuses = Object.values(ApprovalStatus);
export const tabParams: Record<ApprovalTab, ApprovalsListParams> = {
  waiting: { limit: 200 },
  decided: { statuses: statuses.filter((status) => status !== ApprovalStatus.pending) },
  all: { statuses },
};

/**
 * One tab's approvals, newest request first, a page at a time. It takes only
 * the tab, so the open approval never reaches the API. The cursor never leaves
 * this hook (ADR-030).
 *
 * It refreshes while the console is in use and one page is loaded. A tab it
 * leaves is cut back to its first page, as a reload would, so coming back to
 * it refreshes again (AURO-192 design.md, decision 3).
 */
export function useApprovalsListQuery(tab: ApprovalTab) {
  const interval = useRefreshInterval();
  const queryClient = useQueryClient();
  useEffect(() => {
    const queryKey = getApprovalsListInfiniteQueryKey(tabParams[tab]);
    return () => {
      const state = queryClient.getQueryState<InfiniteData<unknown>>(queryKey);
      const loadingMore = state?.fetchStatus === "fetching" && state.fetchMeta?.fetchMore;
      // Nothing to cut. This also leaves a first load alone, which StrictMode's
      // extra cleanup would otherwise cancel.
      if (!loadingMore && (state?.data?.pages.length ?? 0) < 2) return;
      // A Load more or refresh still in flight would write its later pages
      // back over the cut. TanStack cancels it by itself only when nothing
      // else watches the query, and Waiting's count still watches Waiting's.
      // Cancelling puts back the state from before it, at once, so the cut
      // lands after.
      void queryClient.cancelQueries({ queryKey, exact: true });
      queryClient.setQueryData<InfiniteData<unknown>>(
        queryKey,
        (data) =>
          data && { pages: data.pages.slice(0, 1), pageParams: data.pageParams.slice(0, 1) },
      );
    };
  }, [queryClient, tab]);
  return useApprovalsListInfinite(tabParams[tab], {
    query: {
      refetchInterval: onePageOnly(interval),
      meta: { refresh: true },
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
