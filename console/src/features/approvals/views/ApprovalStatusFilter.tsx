import { Select, type SelectOption } from "../../../shared/components/ui";
import { oneOf } from "../../../shared/utils/search-params";
import { approvalStatusLabels } from "../constants/labels";
import { ApprovalStatus } from "../services/approval-types";

const statusOptions: SelectOption[] = Object.values(ApprovalStatus).map((id) => ({
  id,
  label: approvalStatusLabels[id],
}));

export type ApprovalStatusFilterProps = {
  status: ApprovalStatus;
  onChange: (status: ApprovalStatus) => void;
};

export function ApprovalStatusFilter({ status, onChange }: ApprovalStatusFilterProps) {
  return (
    <Select
      label="Status"
      options={statusOptions}
      value={status}
      onChange={(id) => onChange(oneOf(ApprovalStatus, id) ?? ApprovalStatus.pending)}
    />
  );
}
