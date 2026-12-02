import { useEffect } from "react";
import { useApprovalsListInfinite } from "../../../shared/api/client";
import { onePageOnly, useRefreshInterval } from "../../../shared/hooks/use-refresh-interval";

/**
 * Every pending approval, newest first, by `requestedAt` then id, so the
 * oldest is the last row. This hook follows `nextCursor` until there is none.
 * `hasNextPage` stays true until then, and a reader treats that as still
 * loading. The tiles take the oldest's age from it, and the banner shows the
 * oldest and finds the open approval among the rows. The cursor never leaves
 * this hook (ADR-030). It refreshes while the console is in use, and stops
 * once it has followed a second page, above 200 pending.
 */
export function usePendingApprovalsQuery() {
  const interval = useRefreshInterval();
  const query = useApprovalsListInfinite(
    { status: "pending", limit: 200 },
    {
      query: {
        refetchInterval: onePageOnly(interval),
        meta: { refresh: true },
        initialPageParam: undefined,
        getNextPageParam: (last) => last.data.nextCursor,
        select: (data) => data.pages.flatMap((page) => page.data.items),
      },
    },
  );
  const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = query;
  useEffect(() => {
    // The tiles and the banner both read this hook, so both effects can ask
    // for the same page in one commit. Without cancelRefetch: false the second
    // call cancels the first and asks again.
    if (hasNextPage && !isFetchingNextPage && !isFetchNextPageError) {
      void fetchNextPage({ cancelRefetch: false });
    }
  }, [hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage]);
  return query;
}
