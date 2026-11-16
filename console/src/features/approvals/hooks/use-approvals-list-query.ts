import { useApprovalsListInfinite } from "../../../shared/api/client";
import type { ApprovalsSearch } from "../utils/search-params";

/**
 * The approvals with one status, newest request first, a page at a time. With
 * no status the API lists pending ones. The cursor never leaves this hook (ADR-030).
 */
export function useApprovalsListQuery(search: ApprovalsSearch) {
  return useApprovalsListInfinite(search, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
