import { useEffect } from "react";
import { usePoliciesListInfinite } from "../../../shared/api/client";
import { PolicyStatus } from "../services/policy-types";

// Active and not-applied policies, so a retired one doesn't show (design.md, decision 1).
const params = { status: [PolicyStatus.active, PolicyStatus.not_applied], limit: 200 };

/**
 * Every policy. The page searches, filters and counts them itself, so this loads
 * all the pages rather than one at a time. The cursor never leaves this hook (ADR-030).
 */
export function usePoliciesListQuery() {
  const query = usePoliciesListInfinite(params, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
  const { hasNextPage, isFetching, isFetchNextPageError, fetchNextPage } = query;
  useEffect(() => {
    if (hasNextPage && !isFetching && !isFetchNextPageError) void fetchNextPage();
  }, [hasNextPage, isFetching, isFetchNextPageError, fetchNextPage]);
  return query;
}
