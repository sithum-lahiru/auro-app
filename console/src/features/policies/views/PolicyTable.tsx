import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional } from "@astryxdesign/core/Table";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import { formatDay } from "../../../shared/utils/format";
import { timeOf } from "../../../shared/utils/sort-rows";
import { policySourceLabels } from "../constants/labels";
import { type PolicyRow, PolicyStatus } from "../services/policy-types";
import { PolicyStatusChip } from "./PolicyDetail";
import { PolicyName } from "./PolicyName";

export type PolicyTableProps = {
  /** The policies to show, already filtered. */
  policies: PolicyRow[];
  emptyTitle: string;
  onOpen: (key: string) => void;
};

const statuses: PolicyStatus[] = [
  PolicyStatus.active,
  PolicyStatus.not_applied,
  PolicyStatus.retired,
];

/** The client's policies. A click anywhere on a row opens its policy, as its name does. */
export function PolicyTable({ policies, emptyTitle, onOpen }: PolicyTableProps) {
  const columns: SortedColumn<PolicyRow>[] = [
    {
      key: "name",
      header: "Policy name",
      sortBy: ({ name }) => name,
      width: proportional(2, { minWidth: 200 }),
      renderCell: (policy) => <PolicyName policy={policy} onOpen={onOpen} />,
    },
    {
      key: "status",
      header: "Status",
      // On first.
      sortBy: ({ status }) => statuses.indexOf(status),
      renderCell: (policy) => <PolicyStatusChip status={policy.status} />,
    },
    {
      key: "origin",
      header: "Source",
      sortBy: ({ origin }) => policySourceLabels[origin],
      renderCell: (policy) => policySourceLabels[policy.origin],
    },
    { key: "ruleCount", header: "Rules", sortBy: ({ ruleCount }) => ruleCount },
    {
      key: "lastApply",
      header: "Last changed",
      sortBy: ({ lastApply }) => timeOf(lastApply?.finishedAt),
      renderCell: ({ lastApply }) =>
        lastApply?.finishedAt ? formatDay(lastApply.finishedAt) : "Not yet",
    },
  ];
  return (
    <SortedTable
      aria-label="Policies"
      data={policies}
      defaultSort={{ key: "status", direction: "ascending" }}
      columns={columns}
      idKey="id"
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
