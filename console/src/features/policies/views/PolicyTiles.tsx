import { Card } from "../../../shared/components/ui";
import type { PolicyCounts } from "../services/policy-types";

export type PolicyTilesProps = {
  /** Absent while the counts load, or after a failed first load: each number reads "—". */
  counts?: PolicyCounts;
};

const numbers = new Intl.NumberFormat();

/**
 * One tile. The number and its label are one paragraph, and the label is one
 * string, with its detail after " · ", so a screen reader reads them as the
 * prototype writes them: "3 Active · 2 Auro defaults, 1 custom" (decision 6).
 */
function Tile({ value, label }: { value?: number; label: string }) {
  return (
    <Card>
      <p className="flex flex-col">
        <span className="font-mono text-2xl font-medium tracking-tight text-ink">
          {value === undefined ? "—" : numbers.format(value)}
        </span>
        <span className="text-sm text-ink-muted">{label}</span>
      </p>
    </Card>
  );
}

/** A label, with its detail after " · " when there is one. */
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
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <Tile
        value={counts ? counts.activeAuroDefault + counts.activeCustom : undefined}
        label={withDetail("Active", counts && activeDetail(counts))}
      />
      <Tile value={counts?.rulesInUse} label={withDetail("Rules in use", sharedDetail)} />
      <Tile value={counts?.notApplied} label="Defaults not applied" />
    </div>
  );
}
