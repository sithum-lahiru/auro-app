import { oneOf } from "../../../shared/utils/search-params";

export const PoliciesTab = { yours: "yours", library: "library" } as const;
export type PoliciesTab = (typeof PoliciesTab)[keyof typeof PoliciesTab];

export const StatusFilterValue = { on: "on", off: "off" } as const;
export type StatusFilterValue = (typeof StatusFilterValue)[keyof typeof StatusFilterValue];

export const SourceFilter = { all: "all", library: "library", own: "own" } as const;
export type SourceFilter = (typeof SourceFilter)[keyof typeof SourceFilter];

export const LibraryFilter = { available: "available", added: "added" } as const;
export type LibraryFilter = (typeof LibraryFilter)[keyof typeof LibraryFilter];

/**
 * The view state of /policies. A default stays out of the URL: the client's own
 * tab, policies that are on, every source, and library policies not added yet.
 * `policy` is the one in the side panel.
 */
export type PoliciesSearch = {
  tab?: "library";
  status?: "off";
  source?: Exclude<SourceFilter, "all">;
  library?: "added";
  q?: string;
  policy?: string;
};

/**
 * A registry key's shape (internal/policy/validate.go). The generated client puts
 * the key into the path unencoded, so anything else, such as `../summary`, could
 * reach another API path (design.md, decision 3).
 */
const keyPattern = /^[a-z0-9][a-z0-9._-]{0,127}$/;

/** Keeps the values the page has, and drops anything else (ADR-017). */
export function validatePoliciesSearch(raw: Record<string, unknown>): PoliciesSearch {
  const search: PoliciesSearch = {};
  if (raw.tab === PoliciesTab.library) search.tab = raw.tab;
  if (raw.status === StatusFilterValue.off) search.status = raw.status;
  const source = oneOf(SourceFilter, raw.source);
  if (source && source !== "all") search.source = source;
  if (raw.library === LibraryFilter.added) search.library = raw.library;
  // The router reads ?q=365 as a number.
  const q = typeof raw.q === "number" ? String(raw.q) : raw.q;
  if (typeof q === "string" && q.length > 0 && q.length <= 100) search.q = q;
  if (typeof raw.policy === "string" && keyPattern.test(raw.policy)) search.policy = raw.policy;
  return search;
}
