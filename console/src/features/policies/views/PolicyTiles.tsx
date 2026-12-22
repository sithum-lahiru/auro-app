import { StatTile } from "../../../shared/components/ui";
import type { PolicyCounts } from "../services/policy-types";

export type PolicyTilesProps = {
  /** Absent while the counts load, or after a failed first load: each number reads "—". */
  counts?: PolicyCounts;
};

const numbers = new Intl.NumberFormat();

/**
 * A label, with its detail after " · " when there is one. It's one string, so a
 * screen reader reads a tile as the prototype writes it: "3 Active · 2 Auro
 * defaults, 1 custom" (decision 6).
 */
const withDetail = (label: string, detail?: string) => (detail ? `${label} · ${detail}` : label);

function activeDetail({ activeAuroDefault, activeCustom }: PolicyCounts) {
  const defaults = activeAuroDefault === 1 ? "Auro default" : "Auro defaults";
  return `${numbers.format(activeAuroDefault)} ${defaults}, ${numbers.format(activeCustom)} custom`;
}

/**
 * The Policies screen's three numbers, in the mockup's order. The last counts
 * Auro defaults not applied, so it takes the mockup's label (AURO-188). A
 * policy's own status chip still reads "Not applied".
 */
export function PolicyTiles({ counts }: PolicyTilesProps) {
  const sharedDetail =
    counts && counts.rulesShared > 0 ? `${numbers.format(counts.rulesShared)} shared` : undefined;
  return (
    <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
      <StatTile value={counts ? counts.activeAuroDefault + counts.activeCustom : undefined}>
        {withDetail("Active", counts && activeDetail(counts))}
      </StatTile>
      <StatTile value={counts?.rulesInUse}>{withDetail("Rules in use", sharedDetail)}</StatTile>
      <StatTile value={counts?.notApplied}>Defaults not applied</StatTile>
    </div>
  );
}
