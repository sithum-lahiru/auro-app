import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional } from "@astryxdesign/core/Table";
import { PersonAvatar } from "../../../shared/components/astryx/PersonAvatar";
import { ResultMark } from "../../../shared/components/astryx/ResultMark";
import { RowName } from "../../../shared/components/astryx/RowName";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import { trailEntryLabels, trailResultLabels } from "../../../shared/constants/trail-labels";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatTime } from "../../../shared/utils/format";
import { timeOf } from "../../../shared/utils/sort-rows";
import { actionIcon } from "../utils/action-icon";
import { whoOf } from "../utils/who";

export type TrailTableProps = {
  records: TrailRecord[];
  /** How many of them show. */
  limit: number;
  /** To name the policy behind each record. */
  policies: DemoPolicy[];
  emptyTitle: string;
  onOpen: (id: string) => void;
};

/** The records, newest first until a heading is pressed. A row opens its details. */
export function TrailTable({ records, limit, policies, emptyTitle, onOpen }: TrailTableProps) {
  const names = new Map(policies.map((policy) => [policy.id, policy.name]));
  const policyOf = ({ policyId, result }: TrailRecord) =>
    (policyId && names.get(policyId)) ?? (result === "changed" ? "" : "None");
  // Each share matches its smallest width. Otherwise the table grows to keep the shares,
  // and the last column goes off the edge.
  const columns: SortedColumn<TrailRecord>[] = [
    {
      key: "did",
      header: "Action taken",
      sortBy: ({ did }) => did,
      width: proportional(1.8, { minWidth: 180 }),
      renderCell: (record) => (
        <RowName
          icon={actionIcon(record)}
          name={record.did}
          detail={record.on}
          onOpen={() => onOpen(record.id)}
        />
      ),
    },
    {
      key: "result",
      header: "Result",
      sortBy: ({ result }) => trailResultLabels[result],
      width: proportional(1.68, { minWidth: 168 }),
      renderCell: (record) => <ResultMark record={record} />,
    },
    {
      key: "entry",
      header: "Entry point",
      sortBy: ({ entry }) => trailEntryLabels[entry],
      width: proportional(0.88, { minWidth: 88 }),
      renderCell: ({ entry }) => trailEntryLabels[entry],
    },
    {
      key: "rule",
      header: "Policy",
      // A person's change has no policy.
      sortBy: (record) => policyOf(record) || undefined,
      width: proportional(1.13, { minWidth: 113 }),
      renderCell: policyOf,
    },
    {
      key: "at",
      header: "Date & time",
      sortBy: ({ at }) => timeOf(at),
      width: proportional(1.73, { minWidth: 173 }),
      renderCell: ({ at }) => (
        <time dateTime={at} className="whitespace-nowrap">
          {formatTime(at)}
        </time>
      ),
    },
    {
      key: "who",
      header: "Origin",
      sortBy: (record) => whoOf(record).name,
      width: proportional(0.83, { minWidth: 83 }),
      renderCell: (record) => <PersonAvatar {...whoOf(record)} />,
    },
  ];
  return (
    <SortedTable
      aria-label="Audit Trail"
      data={records}
      limit={limit}
      defaultSort={{ key: "at", direction: "descending" }}
      columns={columns}
      idKey="id"
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
