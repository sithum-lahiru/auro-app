import { useDecisionsGet } from "../api/client";

/**
 * How the pending decision behind an approval identified its actor, for the
 * approval panel's identity line. Only admin and auditor can read a decision,
 * so the caller enables it for those roles alone, and an approver makes no
 * request. The key is the one /decisions' panel uses, so the two share a
 * cache, and the decide mutation's refresh already invalidates it.
 */
export function useIdentificationQuery(pendingDecisionId: string | undefined, enabled: boolean) {
  return useDecisionsGet(pendingDecisionId ?? "", {
    query: {
      enabled: enabled && pendingDecisionId !== undefined,
      select: (response) => response.data.identification,
    },
  });
}
