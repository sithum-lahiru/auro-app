import type { PolicySummary } from "../services/policy-types";

/** Whether a policy's name holds the search text, whatever its case. With no name, its key is its name. */
export function matchesName({ name, key }: Pick<PolicySummary, "name" | "key">, q: string) {
  return (name ?? key).toLowerCase().includes(q.trim().toLowerCase());
}
