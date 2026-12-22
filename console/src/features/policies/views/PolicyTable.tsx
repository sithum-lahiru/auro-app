import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { rowClick } from "../../../shared/components/astryx/row-click";
import { formatDate } from "../../../shared/utils/format";
import { policySourceLabels } from "../constants/labels";
import type { PolicyRow } from "../services/policy-types";
import { PolicyStatusChip } from "./PolicyDetail";
import { PolicyName } from "./PolicyName";

export type PolicyTableProps = {
  /** The policies to show, already filtered. */
  policies: PolicyRow[];
  emptyTitle: string;
  onOpen: (key: string) => void;
};

/** The client's policies. A click anywhere on a row opens its policy, as its name does. */
export function PolicyTable({ policies, emptyTitle, onOpen }: PolicyTableProps) {
  const columns: TableColumn<PolicyRow>[] = [
    {
      key: "name",
      header: "Policy name",
      width: proportional(2, { minWidth: 200 }),
      renderCell: (policy) => <PolicyName policy={policy} onOpen={onOpen} />,
    },
    {
      key: "origin",
      header: "Source",
      renderCell: (policy) => policySourceLabels[policy.origin],
    },
    { key: "ruleCount", header: "Rules" },
    {
      key: "status",
      header: "Status",
      renderCell: (policy) => <PolicyStatusChip status={policy.status} />,
    },
    {
      key: "lastApply",
      header: "Last changed",
      renderCell: ({ lastApply }) =>
        lastApply?.finishedAt ? formatDate(lastApply.finishedAt) : "Not yet",
    },
  ];
  return (
    <Table
      aria-label="Policies"
      data={policies}
      columns={columns}
      idKey="id"
      hasHover
      plugins={{ rowClick }}
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
