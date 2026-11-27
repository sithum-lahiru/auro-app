import { useDecisionsListInfinite } from "../../../shared/api/client";

/**
 * The five newest decisions, from the first page only: the card links to Audit
 * trail for more, so it never asks for a second page (ADR-030).
 */
export function useRecentDecisionsQuery() {
  return useDecisionsListInfinite(
    { limit: 5 },
    {
      query: {
        initialPageParam: undefined,
        getNextPageParam: (last) => last.data.nextCursor,
        select: (data) => data.pages[0]?.data.items ?? [],
      },
    },
  );
}
