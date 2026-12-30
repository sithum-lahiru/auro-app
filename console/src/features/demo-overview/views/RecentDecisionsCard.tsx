import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional } from "@astryxdesign/core/Table";
import { ResultMark } from "../../../shared/components/astryx/ResultMark";
import { RowLink } from "../../../shared/components/astryx/RowLink";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import { Card, Link, Text } from "../../../shared/components/ui";
import { trailResultLabels } from "../../../shared/constants/trail-labels";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatTime } from "../../../shared/utils/format";
import { timeOf } from "../../../shared/utils/sort-rows";

export type RecentDecisionsCardProps = {
  /** Every action, newest first. The newest 8 show. */
  records: TrailRecord[];
  policies: DemoPolicy[];
  onOpen: (id: string) => void;
};

/** The newest things AI did. A row opens its record in Audit Trail. */
export function RecentDecisionsCard({ records, policies, onOpen }: RecentDecisionsCardProps) {
  const whyOf = ({ policyId, reason }: TrailRecord) =>
    policies.find((policy) => policy.id === policyId)?.name ?? reason;
  const columns: SortedColumn<TrailRecord>[] = [
    {
      key: "at",
      header: "Date & time",
      sortBy: ({ at }) => timeOf(at),
      width: proportional(1.7, { minWidth: 170 }),
      renderCell: ({ at }) => (
        <time dateTime={at} className="whitespace-nowrap">
          {formatTime(at)}
        </time>
      ),
    },
    {
      key: "agent",
      header: "Origin",
      sortBy: ({ agent }) => agent,
      width: proportional(1.16, { minWidth: 116 }),
      renderCell: ({ agent, person }) => (
        <span className="flex flex-col">
          <Text>{agent}</Text>
          {person ? <Text variant="caption">for {person}</Text> : null}
        </span>
      ),
    },
    {
      key: "did",
      header: "Action taken",
      sortBy: ({ did }) => did,
      width: proportional(1.16, { minWidth: 116 }),
      renderCell: ({ id, did, on }) => (
        <span className="flex flex-col items-start">
          <RowLink onOpen={() => onOpen(id)}>{did}</RowLink>
          {on ? <Text variant="caption">{on}</Text> : null}
        </span>
      ),
    },
    {
      key: "result",
      header: "Result",
      sortBy: ({ result }) => trailResultLabels[result],
      width: proportional(1.7, { minWidth: 170 }),
      renderCell: (record) => <ResultMark record={record} />,
    },
    {
      key: "reason",
      header: "Why",
      sortBy: whyOf,
      width: proportional(1.26, { minWidth: 126 }),
      renderCell: whyOf,
    },
  ];
  return (
    <Card
      title="Recent decisions"
      aside={<Link href="/decisions">Show all</Link>}
      padding="none"
      // The title lines up with the table's first column, not with the other cards' text.
      className="overflow-clip pb-1 [&>div:first-child]:px-3"
    >
      <SortedTable
        aria-label="Recent decisions"
        data={records.slice(0, 8)}
        defaultSort={{ key: "at", direction: "descending" }}
        columns={columns}
        idKey="id"
        emptyState={<EmptyState title="No decision yet" isCompact />}
      />
    </Card>
  );
}
