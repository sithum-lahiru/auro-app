import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import { Chip, type TableColumn, Text } from "../../../shared/components/ui";
import { policyOriginLabels } from "../../../shared/constants/policy-origin-labels";
import { policyStatusLabels } from "../constants/labels";
import type { PolicySummary } from "../services/policy-types";
import { versionLabel } from "../utils/version-label";

export type PolicyTableProps = {
  policies: PolicySummary[];
  selectedKey?: string;
  onOpen: (key: string) => void;
} & Pick<
  LoadMoreTableProps<PolicySummary>,
  "hasMore" | "isLoadingMore" | "onLoadMore" | "loadMoreError"
>;

const columns: TableColumn[] = [
  { id: "policy", name: "Policy", isRowHeader: true },
  { id: "source", name: "Source" },
  { id: "rules", name: "Rules" },
  { id: "status", name: "Status" },
];

// The key, not the id, since the key is what `?policy=` carries.
const rowKey = (policy: PolicySummary) => policy.key;

function renderCell(policy: PolicySummary, columnId: string) {
  switch (columnId) {
    case "policy":
      // With no name, the key, as the Overview's card shows it (design.md, decision 9).
      return (
        <span className="flex flex-col">
          <Text>{policy.name ?? policy.key}</Text>
          <span className="font-mono text-xs text-ink-muted">
            {versionLabel(policy.version, policy.baseVersion)}
          </span>
        </span>
      );
    case "source":
      return policyOriginLabels[policy.origin];
    case "rules":
      return <Text variant="mono">{policy.ruleCount}</Text>;
    case "status": {
      const { label, tone } = policyStatusLabels[policy.status];
      return <Chip tone={tone}>{label}</Chip>;
    }
  }
}

/** The policies, a page at a time, as the mockup's table. */
export function PolicyTable({ policies, selectedKey, onOpen, ...paging }: PolicyTableProps) {
  return (
    <LoadMoreTable
      aria-label="Policies"
      columns={columns}
      rows={policies}
      rowKey={rowKey}
      renderCell={renderCell}
      selectedKey={selectedKey ?? null}
      onRowAction={onOpen}
      {...paging}
    />
  );
}
