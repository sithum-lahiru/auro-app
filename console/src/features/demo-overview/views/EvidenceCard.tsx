import { Card, Chip, Link, Text } from "../../../shared/components/ui";
import { packChips } from "../../../shared/constants/pack-chips";
import type { DemoPack } from "../../../shared/services/demo/trail-types";
import { formatDay } from "../../../shared/utils/format";
import { periodText } from "../../../shared/utils/pack-label";
import { countOf } from "../../../shared/utils/plural";
import { CardRow } from "./CardRow";

export type EvidenceCardProps = {
  /** The newest pack. */
  pack?: DemoPack;
  gapCount: number;
  canCreate: boolean;
};

export function EvidenceCard({ pack, gapCount, canCreate }: EvidenceCardProps) {
  return (
    <Card
      title="Evidence"
      aside={canCreate ? <Link href="/evidence?create=true">Create a pack</Link> : undefined}
    >
      {pack ? (
        <ul>
          <CardRow
            aside={<Chip tone={packChips[pack.status].tone}>{packChips[pack.status].label}</Chip>}
          >
            {pack.status === "ready" ? (
              <Link href={`/evidence?pack=${pack.id}`} className="self-start">
                {periodText(pack)}
              </Link>
            ) : (
              <Text>{periodText(pack)}</Text>
            )}
            <Text variant="caption">
              {pack.policy?.name ?? "All policies"}. Created {formatDay(pack.createdAt)}
              {gapCount > 0 ? `. ${countOf(gapCount, "gap")}` : ""}
            </Text>
          </CardRow>
        </ul>
      ) : (
        <Text as="p" variant="muted">
          No evidence pack yet.
        </Text>
      )}
    </Card>
  );
}
