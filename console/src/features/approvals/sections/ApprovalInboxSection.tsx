import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { approvalStatusLabels } from "../constants/labels";
import { useApprovalsListQuery } from "../hooks/use-approvals-list-query";
import { ApprovalStatus } from "../services/approval-types";
import { ApprovalTable } from "../views/ApprovalTable";

export type ApprovalInboxSectionProps = { status?: ApprovalStatus };

export function ApprovalInboxSection({
  status = ApprovalStatus.pending,
}: ApprovalInboxSectionProps) {
  const query = useApprovalsListQuery({ status });
  if (query.isPending) {
    return <Spinner label="Loading approvals" className="self-center" />;
  }
  // A failed Load more or background refresh keeps the rows already loaded.
  if (query.isError && query.data === undefined) {
    return (
      <LoadProblem
        title={problemOf(query.error)?.title}
        denied={statusOf(query.error) === 403}
        onRetry={() => query.refetch()}
      />
    );
  }
  if (query.data.length === 0) {
    return status === ApprovalStatus.pending ? (
      <EmptyState title="No pending approvals" description="Nothing is waiting for an approver." />
    ) : (
      <EmptyState
        title={`No ${approvalStatusLabels[status].toLowerCase()} approvals`}
        description="None have this status yet."
      />
    );
  }
  return (
    <ApprovalTable
      approvals={query.data}
      status={status}
      hasMore={query.hasNextPage}
      isLoadingMore={query.isFetchingNextPage}
      onLoadMore={() => query.fetchNextPage()}
      loadMoreError={
        query.isFetchNextPageError
          ? (problemOf(query.error)?.title ?? "The next page didn't load.")
          : undefined
      }
    />
  );
}
