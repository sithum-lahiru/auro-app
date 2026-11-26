import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { ApprovalInboxSection } from "../sections/ApprovalInboxSection";
import { ApprovalStatus } from "../services/approval-types";
import type { ApprovalsSearch } from "../utils/search-params";
import { ApprovalStatusFilter } from "../views/ApprovalStatusFilter";

export type ApprovalsScreenProps = {
  search: ApprovalsSearch;
  onStatusChange: (status: ApprovalStatus) => void;
};

/** The approvals inbox: pending approvals by default, or those with another status. */
export function ApprovalsScreen({ search, onStatusChange }: ApprovalsScreenProps) {
  const status = search.status ?? ApprovalStatus.pending;
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title="Approvals" />
      <div className="flex gap-4">
        <ApprovalStatusFilter status={status} onChange={onStatusChange} />
      </div>
      <div className="flex min-w-0 flex-col">
        <ApprovalInboxSection status={status} />
      </div>
    </div>
  );
}
