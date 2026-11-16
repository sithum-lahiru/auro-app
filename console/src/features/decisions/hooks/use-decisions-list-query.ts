import { useDecisionsListInfinite } from "../../../shared/api/client";
import type { DecisionsFilter } from "../utils/search-params";

/**
 * The decision list, newest first, a page at a time. Each page's nextCursor
 * asks for the next, and the cursor never leaves this hook (ADR-030).
 */
export function useDecisionsListQuery(filter: DecisionsFilter) {
  return useDecisionsListInfinite(filter, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
