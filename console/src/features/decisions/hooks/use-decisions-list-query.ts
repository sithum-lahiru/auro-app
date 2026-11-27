import { keepPreviousData } from "@tanstack/react-query";
import { useDecisionsListInfinite } from "../../../shared/api/client";
import type { DecisionsFilter } from "../utils/search-params";

/**
 * The decision list, newest first, a page at a time. Each page's nextCursor
 * asks for the next, and the cursor never leaves this hook (ADR-030).
 *
 * `from` is where the range starts, and is absent for the default 30 days,
 * which the API applies itself. `to` is never sent, so the range ends at the
 * API's own clock. A new `from` is a new list from page one, and the rows
 * already shown stay on screen until its first page arrives.
 */
export function useDecisionsListQuery(filter: DecisionsFilter, from?: string) {
  const params = { entryPoint: filter.entryPoint, result: filter.result, from };
  return useDecisionsListInfinite(params, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
      placeholderData: keepPreviousData,
    },
  });
}
