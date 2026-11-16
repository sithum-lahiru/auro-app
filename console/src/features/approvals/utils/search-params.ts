import { oneOf } from "../../../shared/utils/search-params";
import { ApprovalStatus } from "../services/approval-types";

/**
 * The view state of /approvals. No status means pending, the API's default, so
 * the inbox's own URL stays plain. The cursor is never here (ADR-030).
 */
export type ApprovalsSearch = { status?: ApprovalStatus };

/** Keeps the status when it's one the API knows, and drops anything else (ADR-017). */
export function validateApprovalsSearch(raw: Record<string, unknown>): ApprovalsSearch {
  const status = oneOf(ApprovalStatus, raw.status);
  return status && status !== ApprovalStatus.pending ? { status } : {};
}
