import { oneOf, uuidOf } from "../../../shared/utils/search-params";

/** The inbox's three views: what waits for a person, what was decided, and everything. */
export const ApprovalTab = { waiting: "waiting", decided: "decided", all: "all" } as const;
export type ApprovalTab = (typeof ApprovalTab)[keyof typeof ApprovalTab];

/**
 * The view state of /approvals: the tab, and the open approval. Waiting, the
 * default, stays out, so the inbox's own URL stays plain. The cursor is never
 * here (ADR-030).
 */
export type ApprovalsSearch = { tab?: Exclude<ApprovalTab, "waiting">; approval?: string };

/**
 * Keeps a tab the inbox has and an approval id that's a UUID, and drops
 * anything else, so it falls back to the default (ADR-017). That includes an
 * old `?status=`, which the tabs replaced.
 */
export function validateApprovalsSearch(raw: Record<string, unknown>): ApprovalsSearch {
  const search: ApprovalsSearch = {};
  const tab = oneOf(ApprovalTab, raw.tab);
  if (tab && tab !== ApprovalTab.waiting) search.tab = tab;
  const approval = uuidOf(raw.approval);
  if (approval) search.approval = approval;
  return search;
}
