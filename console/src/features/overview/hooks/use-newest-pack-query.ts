import { useEvidencePacksListInfinite } from "../../../shared/api/client";

/** The newest evidence pack, or null with none. The list is newest first. */
export function useNewestPackQuery() {
  return useEvidencePacksListInfinite(
    { limit: 1 },
    {
      query: {
        initialPageParam: undefined,
        getNextPageParam: (last) => last.data.nextCursor,
        select: (data) => data.pages[0]?.data.items[0] ?? null,
      },
    },
  );
}
