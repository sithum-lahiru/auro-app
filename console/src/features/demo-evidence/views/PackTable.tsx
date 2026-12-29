import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { Text } from "@astryxdesign/core/Text";
import { EvidenceIcon } from "../../../shared/components/astryx/icons";
import { PersonPicture } from "../../../shared/components/astryx/PersonPicture";
import { RowName } from "../../../shared/components/astryx/RowName";
import { Chip } from "../../../shared/components/ui";
import { packChips } from "../../../shared/constants/pack-chips";
import type { DemoPack } from "../../../shared/services/demo/trail-types";
import { formatDate } from "../../../shared/utils/format";
import { packText, periodText } from "../../../shared/utils/pack-label";
import { countOf } from "../../../shared/utils/plural";
import { policyNameOf } from "../utils/report";

export type PackRow = DemoPack & { actionCount: number; gapCount: number };

export type PackTableProps = {
  packs: PackRow[];
  emptyTitle: string;
  /** Whether this person can make a failed pack again. */
  canRetry: boolean;
  onOpen: (id: string) => void;
  onDownload: (id: string) => void;
  onRetry: (id: string) => void;
};

/** Every pack, newest first. Only one that's ready opens. */
export function PackTable(props: PackTableProps) {
  const { packs, emptyTitle, canRetry, onOpen, onDownload, onRetry } = props;
  // Each share matches its smallest width. Otherwise the table grows to keep the shares,
  // and Download goes off the edge.
  const columns: TableColumn<PackRow>[] = [
    {
      key: "period",
      header: "Period",
      width: proportional(2.38, { minWidth: 238 }),
      renderCell: (pack) =>
        pack.status === "ready" ? (
          <RowName
            icon={EvidenceIcon}
            name={periodText(pack)}
            detail={policyNameOf(pack)}
            onOpen={() => onOpen(pack.id)}
          />
        ) : (
          // Lines up with the names above, which have an icon before them.
          <span className="flex flex-col pl-11">
            <Text>{periodText(pack)}</Text>
            <Text type="supporting" color="secondary">
              {policyNameOf(pack)}
            </Text>
          </span>
        ),
    },
    {
      key: "status",
      header: "Status",
      width: proportional(1.42, { minWidth: 142 }),
      renderCell: ({ status }) => (
        <span role="status" className="flex flex-col items-start gap-1">
          <Chip tone={packChips[status].tone}>{packChips[status].label}</Chip>
          {status === "failed" ? (
            <Text type="supporting" color="secondary">
              Auro couldn't read the whole log.
            </Text>
          ) : null}
        </span>
      ),
    },
    {
      key: "actionCount",
      header: "Actions recorded",
      width: proportional(0.86, { minWidth: 86 }),
      renderCell: ({ status, actionCount }) =>
        status === "ready" ? actionCount.toLocaleString("en") : "",
    },
    {
      key: "gapCount",
      header: "Gaps",
      width: proportional(0.88, { minWidth: 88 }),
      renderCell: ({ status, gapCount }) =>
        status !== "ready" ? (
          ""
        ) : gapCount > 0 ? (
          <Chip tone="warning">{countOf(gapCount, "gap")}</Chip>
        ) : (
          "None"
        ),
    },
    {
      key: "createdAt",
      header: "Created",
      width: proportional(0.96, { minWidth: 96 }),
      renderCell: ({ createdAt }) => formatDate(createdAt),
    },
    {
      key: "createdBy",
      header: "By",
      width: proportional(0.52, { minWidth: 52 }),
      renderCell: ({ createdBy }) => <PersonPicture name={createdBy} />,
    },
    {
      key: "actions",
      header: "Download",
      width: proportional(1.04, { minWidth: 104 }),
      renderCell: (pack) =>
        pack.status === "ready" ? (
          <Button
            label={`Download ${packText(pack)} as a ZIP`}
            size="sm"
            onClick={() => onDownload(pack.id)}
          >
            ZIP
          </Button>
        ) : pack.status === "failed" && canRetry ? (
          <Button label={`Try ${packText(pack)} again`} size="sm" onClick={() => onRetry(pack.id)}>
            Try again
          </Button>
        ) : null,
    },
  ];
  return (
    <Table
      aria-label="Evidence"
      data={packs}
      columns={columns}
      idKey="id"
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
