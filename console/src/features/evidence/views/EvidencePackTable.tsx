import {
  LoadMoreTable,
  type LoadMoreTableProps,
} from "../../../shared/components/layout/LoadMoreTable";
import { Chip, Link, type TableColumn } from "../../../shared/components/ui";
import { formatDate, formatTime } from "../../../shared/utils/format";
import { packStatusLabels } from "../constants/labels";
import { type EvidencePack, EvidencePackStatus, packFileUrl } from "../services/evidence-types";

export type EvidencePackTableProps = {
  packs: EvidencePack[];
} & Pick<
  LoadMoreTableProps<EvidencePack>,
  "hasMore" | "isLoadingMore" | "onLoadMore" | "loadMoreError"
>;

const columns: TableColumn[] = [
  { id: "pack", name: "Pack", isRowHeader: true },
  { id: "period", name: "Period" },
  { id: "status", name: "Status" },
  { id: "created", name: "Created" },
  { id: "download", name: "Download" },
];

const rowKey = (pack: EvidencePack) => pack.id;

function renderCell(pack: EvidencePack, columnId: string) {
  switch (columnId) {
    case "pack":
      return <span className="font-mono text-xs">{pack.packKey}</span>;
    case "period":
      return `${formatDate(pack.periodStart)} – ${formatDate(pack.periodEnd)}`;
    case "status": {
      const { label, tone } = packStatusLabels[pack.status];
      return <Chip tone={tone}>{label}</Chip>;
    }
    case "created":
      return formatTime(pack.createdAt);
    case "download":
      // A plain link, so the browser saves the attachment with the session cookie.
      return pack.status === EvidencePackStatus.ready ? (
        <Link href={packFileUrl(pack.id)} download>
          Download
        </Link>
      ) : null;
  }
}

/** The evidence packs, a page at a time. Only a ready pack can be downloaded. */
export function EvidencePackTable({ packs, ...paging }: EvidencePackTableProps) {
  return (
    <LoadMoreTable
      aria-label="Evidence packs"
      columns={columns}
      rows={packs}
      rowKey={rowKey}
      renderCell={renderCell}
      {...paging}
    />
  );
}
