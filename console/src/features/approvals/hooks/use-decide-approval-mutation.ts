import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  approvalsApprove,
  approvalsDeny,
  getApprovalsListInfiniteQueryKey,
  getDecisionsGetQueryKey,
  getDecisionsListInfiniteQueryKey,
  getGetSummaryQueryKey,
} from "../../../shared/api/client";
import { statusOf } from "../../../shared/services/api-error";
import type { ApprovalSummary, DecisionChoice } from "../services/approval-types";

export type DecideVariables = {
  approval: ApprovalSummary;
  choice: DecisionChoice;
  /** The approver's note. Blank means none, and none is sent. */
  note: string;
};

/**
 * Approves or denies one approval. One mutation for both, so the dialog has one
 * pending state and one error. After a decision, and after a 409 or 404, which
 * mean the row is stale, it refreshes the approvals and decisions lists and the
 * pending decision. Success waits for that refresh, so the row has gone by the
 * time the caller's onSuccess runs. It also refreshes the summary behind the
 * sidebar's waiting count, without waiting: a failing summary retries with
 * backoff, and mustn't hold the dialog open. It runs offline too, rather than
 * pausing, so a call fails at once and the dialog, which can't close
 * mid-flight, shows it.
 */
export function useDecideApprovalMutation() {
  const queryClient = useQueryClient();
  const refresh = (approval: ApprovalSummary) => {
    void queryClient.invalidateQueries({ queryKey: getGetSummaryQueryKey() });
    return Promise.all([
      queryClient.invalidateQueries({ queryKey: getApprovalsListInfiniteQueryKey() }),
      queryClient.invalidateQueries({ queryKey: getDecisionsListInfiniteQueryKey() }),
      approval.pendingDecisionId
        ? queryClient.invalidateQueries({
            queryKey: getDecisionsGetQueryKey(approval.pendingDecisionId),
          })
        : undefined,
    ]);
  };
  return useMutation({
    networkMode: "always",
    mutationFn: ({ approval, choice, note }: DecideVariables) => {
      const body = note.trim() === "" ? {} : { note };
      return choice === "approve"
        ? approvalsApprove(approval.id, body)
        : approvalsDeny(approval.id, body);
    },
    onSuccess: (_, { approval }) => refresh(approval),
    onError: (error, { approval }) => {
      const status = statusOf(error);
      if (status === 409 || status === 404) {
        return refresh(approval);
      }
    },
  });
}
