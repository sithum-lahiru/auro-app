import type { StatusTone } from "../../../shared/components/astryx/StatusFilter";
import { trailResultLabels } from "../../../shared/constants/trail-labels";
import { type TrailRecord, TrailResult } from "../../../shared/services/demo/trail-types";

type ResultTab = { value: TrailResult | "all"; label: string; tone: StatusTone };

/** The table's tabs: every result there is, after All. */
export const resultTabs: ResultTab[] = [
  { value: "all", label: "All", tone: "over" },
  { value: TrailResult.allowed, label: trailResultLabels.allowed, tone: "allowed" },
  { value: TrailResult.blocked, label: trailResultLabels.blocked, tone: "refused" },
  { value: TrailResult.flagged, label: trailResultLabels.flagged, tone: "waiting" },
  { value: TrailResult.pending, label: trailResultLabels.pending, tone: "asked" },
  { value: TrailResult.changed, label: trailResultLabels.changed, tone: "changed" },
];

/** The records on one of the tabs. */
export const recordsUnder = (tab: ResultTab["value"], records: TrailRecord[]) =>
  tab === "all" ? records : records.filter(({ result }) => result === tab);
