import { requestTones } from "../../../shared/components/astryx/StatusBadge";
import type { StatusTone } from "../../../shared/components/astryx/StatusFilter";
import { requestStatusLabels } from "../../../shared/constants/access-labels";
import { trailResultLabels } from "../../../shared/constants/trail-labels";
import { RequestStatus } from "../../../shared/services/access/access-types";
import { type TrailRecord, TrailResult } from "../../../shared/services/demo/trail-types";
import { TrailTab } from "./search-params";

export const pageTabs: { value: TrailTab; label: string }[] = [
  { value: TrailTab.all, label: "All" },
  ...Object.values(TrailResult).map((result) => ({
    value: result,
    label: trailResultLabels[result],
  })),
];

/** The records on one of the page's tabs. */
export const recordsOn = (tab: TrailTab, records: TrailRecord[]) =>
  tab === "all" ? records : records.filter((record) => record.result === tab);

export type TableTab = {
  value: TrailResult | RequestStatus | "all";
  label: string;
  tone: StatusTone;
};

/** The table's own tabs, which split what the page's tab lists. Most have nothing to split. */
export const tableTabs: Record<TrailTab, TableTab[]> = {
  all: [
    { value: "all", label: "All", tone: "over" },
    { value: TrailResult.allowed, label: trailResultLabels.allowed, tone: "allowed" },
    { value: TrailResult.blocked, label: trailResultLabels.blocked, tone: "refused" },
    { value: TrailResult.flagged, label: trailResultLabels.flagged, tone: "waiting" },
    { value: TrailResult.pending, label: trailResultLabels.pending, tone: "waiting" },
    { value: TrailResult.changed, label: trailResultLabels.changed, tone: "over" },
  ],
  allowed: [],
  blocked: [],
  flagged: [],
  changed: [],
  pending: [
    { value: "all", label: "All", tone: "over" },
    ...Object.values(RequestStatus).map((status) => ({
      value: status,
      label: requestStatusLabels[status],
      tone: requestTones[status],
    })),
  ],
};

/** The records on one of the table's tabs: those with that result, or that answer. */
export const recordsUnder = (value: TableTab["value"], records: TrailRecord[]) =>
  value === "all"
    ? records
    : records.filter(({ result, approval }) => result === value || approval?.status === value);
