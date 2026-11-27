import { useApprovalsListInfinite } from "../../../shared/api/client";
import type { ApprovalsListParams } from "../../../shared/api/model";
import { ApprovalStatus } from "../../../shared/services/approval-types";
import type { ApprovalTab } from "../utils/search-params";

// What each tab asks the API for (design.md, decision 3). Waiting sends no
// status, so the API lists pending ones, at the largest page, which the
// Waiting count reads too. Decided and All send `statuses`, never with
// `status`, which the API refuses.
const statuses = Object.values(ApprovalStatus);
export const tabParams: Record<ApprovalTab, ApprovalsListParams> = {
  waiting: { limit: 200 },
  decided: { statuses: statuses.filter((status) => status !== ApprovalStatus.pending) },
  all: { statuses },
};

/**
 * One tab's approvals, newest request first, a page at a time. It takes only
 * the tab, so the open approval never reaches the API. The cursor never leaves
 * this hook (ADR-030).
 */
export function useApprovalsListQuery(tab: ApprovalTab) {
  return useApprovalsListInfinite(tabParams[tab], {
    query: {
      initialPageParam: undefined,
      getNextPageParam: (last) => last.data.nextCursor,
      select: (data) => data.pages.flatMap((page) => page.data.items),
    },
  });
}
