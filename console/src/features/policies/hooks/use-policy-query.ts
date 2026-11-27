import { usePoliciesGet } from "../../../shared/api/client";

/** One policy, with its rules in the policy's order and the apply that wrote it. */
export function usePolicyQuery(key: string) {
  return usePoliciesGet(key, { query: { select: (response) => response.data } });
}
