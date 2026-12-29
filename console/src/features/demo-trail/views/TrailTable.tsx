import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Link } from "@astryxdesign/core/Link";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { Text } from "@astryxdesign/core/Text";
import { ResultMark } from "../../../shared/components/astryx/ResultMark";
import { rowClick } from "../../../shared/components/astryx/row-click";
import { trailEntryLabels } from "../../../shared/constants/trail-labels";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatTime } from "../../../shared/utils/format";
import { whoOf } from "../utils/who";

export type TrailTableProps = {
  records: TrailRecord[];
  /** To name the policy behind each record. */
  policies: DemoPolicy[];
  emptyTitle: string;
  onOpen: (id: string) => void;
};

/** The records, newest first. A row opens its details. */
export function TrailTable({ records, policies, emptyTitle, onOpen }: TrailTableProps) {
  const names = new Map(policies.map((policy) => [policy.id, policy.name]));
  // Each share matches its smallest width. Otherwise the table grows to keep the shares,
  // and Result goes off the edge.
  const columns: TableColumn<TrailRecord>[] = [
    {
      key: "at",
      header: "Date and time",
      width: proportional(1.18, { minWidth: 118 }),
      renderCell: ({ at }) => <time dateTime={at}>{formatTime(at)}</time>,
    },
    {
      key: "who",
      header: "Who",
      width: proportional(1.4, { minWidth: 140 }),
      renderCell: (record) => {
        const { name, detail } = whoOf(record);
        return <TwoLines text={name} detail={detail} />;
      },
    },
    {
      key: "did",
      header: "Did what",
      width: proportional(1.4, { minWidth: 140 }),
      renderCell: ({ id, did, on }) => (
        <span className="flex flex-col items-start">
          <Link color="primary" weight="medium" onClick={() => onOpen(id)}>
            {did}
          </Link>
          {on ? (
            <Text type="supporting" color="secondary">
              {on}
            </Text>
          ) : null}
        </span>
      ),
    },
    {
      key: "entry",
      header: "Entry point",
      width: proportional(0.96, { minWidth: 96 }),
      renderCell: ({ entry }) => trailEntryLabels[entry],
    },
    {
      key: "rule",
      header: "Policy",
      width: proportional(1.4, { minWidth: 140 }),
      renderCell: ({ policyId, result }) =>
        (policyId && names.get(policyId)) ?? (result === "changed" ? "" : "None"),
    },
    {
      key: "result",
      header: "Result",
      width: proportional(1.62, { minWidth: 162 }),
      renderCell: (record) => <ResultMark record={record} />,
    },
  ];
  return (
    <Table
      aria-label="Audit Trail"
      data={records}
      columns={columns}
      idKey="id"
      hasHover
      plugins={{ rowClick }}
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}

function TwoLines({ text, detail }: { text: string; detail: string }) {
  return (
    <span className="flex flex-col">
      <Text>{text}</Text>
      <Text type="supporting" color="secondary">
        {detail}
      </Text>
    </span>
  );
}
