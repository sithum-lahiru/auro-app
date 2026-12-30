import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Icon } from "@astryxdesign/core/Icon";
import { pixel, proportional } from "@astryxdesign/core/Table";
import { Tooltip } from "@astryxdesign/core/Tooltip";
import { DownloadIcon, EvidenceIcon, RetryIcon } from "../../../shared/components/astryx/icons";
import { PersonAvatar } from "../../../shared/components/astryx/PersonAvatar";
import { RowName } from "../../../shared/components/astryx/RowName";
import {
  type SortedColumn,
  SortedTable,
  type SortedTableProps,
} from "../../../shared/components/astryx/SortedTable";
import { Chip } from "../../../shared/components/ui";
import { packChips } from "../../../shared/constants/pack-chips";
import type { DemoPack } from "../../../shared/services/demo/trail-types";
import { formatDate } from "../../../shared/utils/format";
import { packText, periodText } from "../../../shared/utils/pack-label";
import { timeOf } from "../../../shared/utils/sort-rows";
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

/** Every pack, newest first until a heading is pressed. Only one that's ready opens. */
export function PackTable(props: PackTableProps) {
  const { packs, emptyTitle, canRetry, onOpen, onDownload, onRetry } = props;
  // Each share matches its smallest width. Otherwise the table grows to keep the shares,
  // and scrolls when it needn't.
  const columns: SortedColumn<PackRow>[] = [
    {
      key: "period",
      header: "Period",
      sortBy: ({ from }) => timeOf(from),
      width: proportional(2.28, { minWidth: 228 }),
      renderCell: (pack) => (
        <RowName
          icon={EvidenceIcon}
          name={periodText(pack)}
          detail={policyNameOf(pack)}
          onOpen={pack.status === "ready" ? () => onOpen(pack.id) : undefined}
        />
      ),
    },
    {
      key: "status",
      header: "Status",
      sortBy: ({ status }) => packChips[status].label,
      width: proportional(1.1, { minWidth: 110 }),
      renderCell: ({ status }) => (
        <span role="status" className="flex">
          {status === "failed" ? (
            <Tooltip content="Auro couldn't read the whole log." touchTrigger="tap">
              {/* A button, so the keyboard and a tap reach the reason too. */}
              <button type="button" className="flex cursor-help rounded-pill">
                <Chip tone={packChips[status].tone} icon="info">
                  {packChips[status].label}
                </Chip>
              </button>
            </Tooltip>
          ) : (
            <Chip tone={packChips[status].tone}>{packChips[status].label}</Chip>
          )}
        </span>
      ),
    },
    {
      key: "actionCount",
      header: "Actions recorded",
      sortBy: ({ status, actionCount }) => (status === "ready" ? actionCount : undefined),
      width: proportional(1.04, { minWidth: 104 }),
      renderCell: ({ status, actionCount }) =>
        status === "ready" ? actionCount.toLocaleString("en") : "",
    },
    {
      key: "gapCount",
      header: "Gaps",
      sortBy: ({ status, gapCount }) => (status === "ready" ? gapCount : undefined),
      width: proportional(0.88, { minWidth: 88 }),
      renderCell: ({ status, gapCount }) =>
        status === "ready" ? gapCount.toLocaleString("en") : "",
    },
    {
      key: "createdAt",
      header: "Created",
      sortBy: ({ createdAt }) => timeOf(createdAt),
      width: proportional(0.96, { minWidth: 96 }),
      renderCell: ({ createdAt }) => formatDate(createdAt),
    },
    {
      key: "createdBy",
      header: "Creator",
      sortBy: ({ createdBy }) => createdBy,
      width: proportional(0.99, { minWidth: 99 }),
      renderCell: ({ createdBy }) => <PersonAvatar name={createdBy} />,
    },
  ];
  const actions: SortedTableProps<PackRow>["actions"] = {
    header: "Actions",
    width: pixel(80),
    renderCell: (pack) =>
      pack.status === "ready" ? (
        <Button
          label={`Download ${packText(pack)} as a ZIP`}
          tooltip="Download ZIP"
          icon={<Icon icon={DownloadIcon} size="xsm" />}
          isIconOnly
          size="sm"
          onClick={() => onDownload(pack.id)}
        />
      ) : pack.status === "failed" && canRetry ? (
        <Button
          label={`Try ${packText(pack)} again`}
          tooltip="Try again"
          icon={<Icon icon={RetryIcon} size="xsm" />}
          isIconOnly
          size="sm"
          className="text-danger-text"
          onClick={() => onRetry(pack.id)}
        />
      ) : null,
  };
  return (
    <SortedTable
      aria-label="Evidence"
      data={packs}
      defaultSort={{ key: "createdAt", direction: "descending" }}
      columns={columns}
      actions={actions}
      idKey="id"
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
