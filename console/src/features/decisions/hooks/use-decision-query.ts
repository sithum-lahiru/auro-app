import { useDecisionsGet } from "../../../shared/api/client";

/** One decision, with its approval and the earlier rows of its chain. */
export function useDecisionQuery(id: string) {
  return useDecisionsGet(id, { query: { select: (response) => response.data } });
}
