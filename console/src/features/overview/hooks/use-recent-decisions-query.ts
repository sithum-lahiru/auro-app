import { useDecisionsListInfinite } from "../../../shared/api/client";
import { useRefreshInterval } from "../../../shared/hooks/use-refresh-interval";

/**
 * The five newest decisions, from the first page only: the card links to Audit
 * trail for more, so it never asks for a second page (ADR-030). It refreshes
 * while the console is in use.
 */
export function useRecentDecisionsQuery() {
  const refetchInterval = useRefreshInterval();
  return useDecisionsListInfinite(
    { limit: 5 },
    {
      query: {
        refetchInterval,
        meta: { refresh: true },
        initialPageParam: undefined,
        getNextPageParam: (last) => last.data.nextCursor,
        select: (data) => data.pages[0]?.data.items ?? [],
      },
    },
  );
}
