import { PolicyMode } from "../../../shared/services/demo/policy-types";
import { oneOf } from "../../../shared/utils/search-params";

export const PolicyTab = { yours: "yours", library: "library" } as const;
export type PolicyTab = (typeof PolicyTab)[keyof typeof PolicyTab];

export const PolicyView = { rules: "rules", log: "log" } as const;
export type PolicyView = (typeof PolicyView)[keyof typeof PolicyView];

/** What the builder is open for. `change` and `copy` name a policy, and `new` may name a library one. */
export const Build = { new: "new", change: "change", copy: "copy" } as const;
export type Build = (typeof Build)[keyof typeof Build];

/** The view state of /policies in the demo. A default stays out of the URL. */
export type PolicySearch = {
  tab?: "library";
  mode?: PolicyMode;
  q?: string;
  /** The policy in the side panel, or in the builder. */
  policy?: string;
  view?: "log";
  /** The library policy in the side panel, or the one the builder starts from. */
  library?: string;
  build?: Build;
};

const idPattern = /^[a-z0-9][a-z0-9-]{0,63}$/;
const idOf = (value: unknown) =>
  typeof value === "string" && idPattern.test(value) ? value : undefined;

/** Keeps the values the page has, and drops anything else (ADR-017). */
export function validatePolicySearch(raw: Record<string, unknown>): PolicySearch {
  const search: PolicySearch = {};
  const policy = idOf(raw.policy);
  const library = policy ? undefined : idOf(raw.library);
  const build = oneOf(Build, raw.build);
  if (raw.tab === PolicyTab.library) search.tab = raw.tab;
  const mode = oneOf(PolicyMode, raw.mode);
  if (mode) search.mode = mode;
  // The router reads ?q=365 as a number.
  const q = typeof raw.q === "number" ? String(raw.q) : raw.q;
  if (typeof q === "string" && q.length > 0 && q.length <= 100) search.q = q;
  if (policy) search.policy = policy;
  if (library) search.library = library;
  if (build === "new" ? !policy : build && policy) search.build = build;
  if (policy && !search.build && raw.view === PolicyView.log) search.view = raw.view;
  return search;
}
