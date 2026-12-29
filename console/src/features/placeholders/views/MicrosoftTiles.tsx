import type { ReactNode } from "react";
import { Card } from "../../../shared/components/ui";
import type { microsoftFigures } from "../constants/placeholder-rows";

export type MicrosoftTilesProps = { figures: typeof microsoftFigures };

type Tone = "plain" | "danger" | "brand";

const numberClasses: Record<Tone, string> = {
  plain: "font-display text-2xl font-light tracking-display text-ink",
  danger: "font-display text-2xl font-light tracking-display text-danger-text",
  brand: "font-display text-2xl font-light tracking-display text-brand-text",
};

const numbers = new Intl.NumberFormat();

// A copy of the Overview's tile, which this feature can't import. It goes when
// the Microsoft screen replaces this page.
function Tile({
  value,
  tone = "plain",
  children,
}: {
  value: number;
  tone?: Tone;
  children: ReactNode;
}) {
  return (
    <Card>
      <p className="flex flex-col">
        <span className={numberClasses[tone]}>{numbers.format(value)}</span>
        <span className="text-sm text-ink-muted">{children}</span>
      </p>
    </Card>
  );
}

/** The Microsoft page's four figures, in the mockup's order. */
export function MicrosoftTiles({ figures }: MicrosoftTilesProps) {
  return (
    <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
      <Tile value={figures.interactions}>Copilot interactions today</Tile>
      <Tile value={figures.touchedLabelled} tone="brand">
        {`Touched labelled data · ${figures.brokeARule} broke a rule`}
      </Tile>
      <Tile value={figures.agentChecks}>
        Studio agent checks · <span className="font-mono">{figures.p95}</span>
      </Tile>
      <Tile value={figures.blockedLive} tone="danger">
        Blocked live, with a reason
      </Tile>
    </div>
  );
}
