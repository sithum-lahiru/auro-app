import { usePoliciesListInfinite } from "../../../shared/api/client";
import { PolicyStatus } from "../services/policy-types";

// Active and not-applied policies, so a retired one doesn't show (design.md, decision 1).
const params = { status: [PolicyStatus.active, PolicyStatus.not_applied] };

/** The policies, a page at a time. The cursor never leaves this hook (ADR-030). */
export function usePoliciesListQuery() {
  return usePoliciesListInfinite(params, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
