import { useGetSummary } from "../../../shared/api/client";

/**
 * The policy counts, from the summary with no range. The `policies` block
 * doesn't depend on the range, and the sidebar's waiting count asks the same
 * key, so one request serves both (design.md, decision 2). A failed refresh
 * keeps the last counts in `data`.
 */
export function usePolicyCountsQuery() {
  return useGetSummary(undefined, { query: { select: (response) => response.data.policies } });
}
