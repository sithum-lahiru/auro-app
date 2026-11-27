import type { ReactNode } from "react";
import { Card } from "../../../shared/components/ui";
import type { PolicyCounts } from "../services/policy-types";

export type PolicyTilesProps = {
  /** Absent while the counts load, or after a failed first load: each number reads "—". */
  counts?: PolicyCounts;
};

const numbers = new Intl.NumberFormat();

/**
 * One tile. The number and its label are one paragraph, so a screen reader
 * reads them together, such as "3 Active 2 Auro defaults, 1 custom".
 */
function Tile({ value, children }: { value?: number; children: ReactNode }) {
  return (
    <Card>
      <p className="flex flex-col">
        <span className="font-mono text-2xl font-medium tracking-tight text-ink">
          {value === undefined ? "—" : numbers.format(value)}
        </span>
        <span className="flex flex-wrap gap-x-2 text-sm text-ink-muted">{children}</span>
      </p>
    </Card>
  );
}

/** The Policies screen's three numbers, in the mockup's order. */
export function PolicyTiles({ counts }: PolicyTilesProps) {
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <Tile value={counts ? counts.activeAuroDefault + counts.activeCustom : undefined}>
        <span>Active</span>
        {counts ? (
          <span>
            {numbers.format(counts.activeAuroDefault)}{" "}
            {counts.activeAuroDefault === 1 ? "Auro default" : "Auro defaults"},{" "}
            {numbers.format(counts.activeCustom)} custom
          </span>
        ) : null}
      </Tile>
      <Tile value={counts?.rulesInUse}>
        <span>Rules in use</span>
        {counts && counts.rulesShared > 0 ? (
          <span>{numbers.format(counts.rulesShared)} shared</span>
        ) : null}
      </Tile>
      <Tile value={counts?.notApplied}>
        <span>Not applied</span>
      </Tile>
    </div>
  );
}
