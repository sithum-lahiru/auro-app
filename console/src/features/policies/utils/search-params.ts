/** The view state of /policies. The cursor is never here (ADR-030). */
export type PoliciesSearch = {
  policy?: string;
};

/**
 * A registry key's shape (internal/policy/validate.go). The generated client puts
 * the key into the path unencoded, so anything else, such as `../summary`, could
 * reach another API path (design.md, decision 3).
 */
const keyPattern = /^[a-z0-9][a-z0-9._-]{0,127}$/;

/**
 * Keeps the search params /policies understands. A bad value is dropped, so it
 * falls back to the default, which is nothing open (ADR-017).
 */
export function validatePoliciesSearch(raw: Record<string, unknown>): PoliciesSearch {
  const search: PoliciesSearch = {};
  if (typeof raw.policy === "string" && keyPattern.test(raw.policy)) {
    search.policy = raw.policy;
  }
  return search;
}
