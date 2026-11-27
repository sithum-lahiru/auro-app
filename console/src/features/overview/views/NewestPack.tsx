import { Button, Chip, Link } from "../../../shared/components/ui";
import { packStatusLabels } from "../../../shared/constants/pack-status-labels";
import { formatDate, formatTime } from "../../../shared/utils/format";
import { type EvidencePack, EvidencePackStatus, packFileUrl } from "../services/overview-types";

export type NewestPackProps = { pack: EvidencePack | null };

/**
 * The newest evidence pack, with its status, and Download only when it's
 * ready: any other pack answers its download with 409. Generating a pack is
 * V-003, so Generate is shown disabled.
 */
export function NewestPack({ pack }: NewestPackProps) {
  const generate = (
    <Button variant="secondary" isDisabled>
      Generate
    </Button>
  );
  if (!pack) {
    return (
      <div className="flex items-center gap-3">
        <p className="flex-1 text-ink-muted">No evidence pack has been generated yet.</p>
        {generate}
      </div>
    );
  }
  const { label, tone } = packStatusLabels[pack.status];
  return (
    <div className="flex items-center gap-3">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex items-center gap-2">
          <span className="font-mono text-xs text-ink">{pack.packKey}</span>
          <Chip tone={tone}>{label}</Chip>
        </span>
        <span className="text-sm text-ink-muted">
          {formatDate(pack.periodStart)} – {formatDate(pack.periodEnd)} · created{" "}
          {formatTime(pack.createdAt)}
        </span>
      </div>
      {pack.status === EvidencePackStatus.ready ? (
        // A plain link, so the browser saves the attachment with the session cookie.
        <Link href={packFileUrl(pack.id)} download>
          Download
        </Link>
      ) : null}
      {generate}
    </div>
  );
}
