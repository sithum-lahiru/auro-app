import type { ReactNode } from "react";
import { Card } from "../../../shared/components/ui";

export type SummaryTilesProps = {
  decisionsToday: number;
  /** Today's change on yesterday, such as "+25%". Absent when there's none to show. */
  change?: string;
  blockedToday: number;
  waiting: number;
  /** How long the oldest waiting approval has waited. Absent with none, or before it loads. */
  oldestAge?: string;
  aiInUse: number;
};

type Tone = "plain" | "danger" | "brand";

type TileProps = { value: number; tone?: Tone; children: ReactNode };

const numberClasses: Record<Tone, string> = {
  plain: "font-mono text-2xl font-medium tracking-tight text-ink",
  danger: "font-mono text-2xl font-medium tracking-tight text-danger-text",
  brand: "font-mono text-2xl font-medium tracking-tight text-brand-text",
};

const numbers = new Intl.NumberFormat();

/**
 * One tile. The number and its label are one paragraph, so a screen reader
 * reads them together, such as "30 AI decisions today +25% vs yesterday".
 */
function Tile({ value, tone = "plain", children }: TileProps) {
  return (
    <Card>
      <p className="flex flex-col">
        <span className={numberClasses[tone]}>{numbers.format(value)}</span>
        <span className="flex flex-wrap gap-x-2 text-sm text-ink-muted">{children}</span>
      </p>
    </Card>
  );
}

/** The Overview's four numbers, in the mockup's order. */
export function SummaryTiles({
  decisionsToday,
  change,
  blockedToday,
  waiting,
  oldestAge,
  aiInUse,
}: SummaryTilesProps) {
  return (
    <div className="grid grid-cols-2 gap-3 @2xl:grid-cols-4">
      <Tile value={decisionsToday}>
        <span>AI decisions today</span>
        {change ? (
          <span>
            <span className="font-mono">{change}</span> vs yesterday
          </span>
        ) : null}
      </Tile>
      <Tile value={blockedToday} tone="danger">
        <span>Blocked today, with a reason</span>
      </Tile>
      <Tile value={waiting} tone="brand">
        <span>Waiting for a person</span>
        {oldestAge ? (
          <span>
            oldest <span className="font-mono">{oldestAge}</span>
          </span>
        ) : null}
      </Tile>
      <Tile value={aiInUse}>
        <span>AI in use: apps, agents, vendor agents</span>
      </Tile>
    </div>
  );
}
