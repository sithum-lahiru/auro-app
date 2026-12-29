import { Link as TextLink } from "@astryxdesign/core/Link";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { ResultMark } from "../../../shared/components/astryx/ResultMark";
import { rowClick } from "../../../shared/components/astryx/row-click";
import { Card, Link, Text } from "../../../shared/components/ui";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatRecent, formatTime } from "../../../shared/utils/format";

export type RecentDecisionsCardProps = {
  records: TrailRecord[];
  policies: DemoPolicy[];
  onOpen: (id: string) => void;
};

/** The newest things AI did. A row opens its record in Audit Trail. */
export function RecentDecisionsCard({ records, policies, onOpen }: RecentDecisionsCardProps) {
  const columns: TableColumn<TrailRecord>[] = [
    {
      key: "at",
      header: "Time",
      width: proportional(1, { minWidth: 84 }),
      renderCell: ({ at }) => (
        <time dateTime={at} title={formatTime(at)}>
          {formatRecent(at)}
        </time>
      ),
    },
    {
      key: "agent",
      header: "Who",
      width: proportional(1.6, { minWidth: 116 }),
      renderCell: ({ agent, person }) => (
        <span className="flex flex-col">
          <Text>{agent}</Text>
          {person ? <Text variant="caption">for {person}</Text> : null}
        </span>
      ),
    },
    {
      key: "did",
      header: "Did what",
      width: proportional(1.6, { minWidth: 116 }),
      renderCell: ({ id, did, on }) => (
        <span className="flex flex-col items-start">
          <TextLink color="primary" onClick={() => onOpen(id)}>
            {did}
          </TextLink>
          {on ? <Text variant="caption">{on}</Text> : null}
        </span>
      ),
    },
    {
      key: "result",
      header: "Result",
      width: proportional(1.7, { minWidth: 142 }),
      renderCell: (record) => <ResultMark record={record} />,
    },
    {
      key: "reason",
      header: "Why",
      width: proportional(1.8, { minWidth: 126 }),
      renderCell: ({ policyId, reason }) =>
        policies.find((policy) => policy.id === policyId)?.name ?? reason,
    },
  ];
  return (
    <Card
      title="Recent decisions"
      aside={<Link href="/decisions">Show all</Link>}
      padding="none"
      className="overflow-clip pb-1"
    >
      <Table
        aria-label="Recent decisions"
        data={records}
        columns={columns}
        idKey="id"
        hasHover
        plugins={{ rowClick }}
      />
    </Card>
  );
}
