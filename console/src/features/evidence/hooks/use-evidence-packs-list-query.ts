import { useEvidencePacksListInfinite } from "../../../shared/api/client";

/** The evidence packs, newest first, a page at a time. The cursor never leaves this hook (ADR-030). */
export function useEvidencePacksListQuery() {
  return useEvidencePacksListInfinite(undefined, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
