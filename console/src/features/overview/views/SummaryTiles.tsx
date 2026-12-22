import { StatTile, Text } from "../../../shared/components/ui";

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
    <div className="grid grid-cols-2 gap-5 @2xl:grid-cols-4">
      <StatTile value={decisionsToday}>
        <span>AI decisions today</span>
        {change ? (
          <span>
            <Text variant="mono">{change}</Text> vs yesterday
          </span>
        ) : null}
      </StatTile>
      <StatTile value={blockedToday} tone="danger">
        <span>Blocked today, with a reason</span>
      </StatTile>
      <StatTile value={waiting} tone="brand">
        <span>Waiting for a person</span>
        {oldestAge ? (
          <span>
            oldest <Text variant="mono">{oldestAge}</Text>
          </span>
        ) : null}
      </StatTile>
      <StatTile value={aiInUse}>
        <span>AI in use: apps, agents, vendor agents</span>
      </StatTile>
    </div>
  );
}
