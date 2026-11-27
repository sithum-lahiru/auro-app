import { useApprovalsListInfinite } from "../../../shared/api/client";
import { tabParams } from "./use-approvals-list-query";

/**
 * The Waiting tab's count: how many approvals the first pending page holds, or
 * "200+" when there's another page. It asks with Waiting's own params, so on
 * Waiting it shares the inbox's query and its one request (design.md,
 * decision 3). Undefined while it loads, or when it fails.
 */
export function useWaitingTabCountQuery() {
  return useApprovalsListInfinite(tabParams.waiting, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => {
        const first = data.pages[0]?.data;
        if (!first) return undefined;
        return first.nextCursor ? "200+" : String(first.items.length);
      },
    },
  });
}
