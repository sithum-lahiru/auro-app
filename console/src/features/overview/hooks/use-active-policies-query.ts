import { useGetSummary, usePoliciesListInfinite } from "../../../shared/api/client";

/**
 * The active policies' first page, of 50 unless the API says otherwise. The
 * card shows that page only, and says so when there are more.
 */
export function useActivePoliciesQuery() {
  return usePoliciesListInfinite(
    { status: ["active"] },
    {
      query: {
        initialPageParam: undefined,
        getNextPageParam: (last) => last.data.nextCursor,
        select: (data) => data.pages[0]?.data.items ?? [],
      },
    },
  );
}

/**
 * How many policies are active, from the summary. The count is as of now, so
 * this asks with no range and shares the sidebar's cached summary rather than
 * making a request of its own. A failure leaves the count out.
 */
export function useActivePolicyCountQuery() {
  return useGetSummary(undefined, {
    query: {
      select: (response) =>
        response.data.policies.activeAuroDefault + response.data.policies.activeCustom,
    },
  });
}
