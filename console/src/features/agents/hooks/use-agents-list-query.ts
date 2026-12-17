import { useAgentsListInfinite } from "../../../shared/api/client";
import { type AgentsListParams, ObjectSource } from "../services/agent-types";

// The registered agents for the grid, and the observed ones for the found card
// (design.md, decision 1).
const registered = { source: [ObjectSource.declared, ObjectSource.seeded] };
const observed = { source: [ObjectSource.observed] };

function useAgentsList(params: AgentsListParams) {
  return useAgentsListInfinite(params, {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}

/** The registered agents, a page at a time. The cursor never leaves this hook (ADR-030). */
export function useAgentsListQuery() {
  return useAgentsList(registered);
}

/** The agents Auro has seen that nobody declared, a page at a time. */
export function useObservedAgentsListQuery() {
  return useAgentsList(observed);
}
