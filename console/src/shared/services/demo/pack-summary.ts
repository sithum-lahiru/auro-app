import { reviewState } from "../../utils/review";
import type { AccessItem } from "../access/access-types";
import { isAction } from "./trail";
import type { DemoPack, TrailRecord } from "./trail-types";

// What a pack holds, worked out from the same records Audit Trail lists. Days are UTC.

const isIn = ({ from, to }: Pick<DemoPack, "from" | "to">, at: string) => {
  const day = at.slice(0, 10);
  return day >= from && day <= to;
};

/** Every record of what AI did in the pack's days, newest first. */
export function packRecords(pack: DemoPack, trail: TrailRecord[]) {
  return trail.filter(
    (record) =>
      isAction(record) &&
      isIn(pack, record.at) &&
      (!pack.policy || record.policyId === pack.policy.id),
  );
}

export type ResultCounts = {
  all: number;
  allowed: number;
  blocked: number;
  flagged: number;
  pending: number;
};

/** Each action once. Going ahead after a yes is a second record of the same one. */
export function countResults(records: TrailRecord[]): ResultCounts {
  const counts: ResultCounts = { all: 0, allowed: 0, blocked: 0, flagged: 0, pending: 0 };
  for (const { result, isRepeat } of records) {
    if (isRepeat || result === "changed") continue;
    counts.all += 1;
    counts[result] += 1;
  }
  return counts;
}

export type Gap = { title: string; detail: string };

const names = (items: AccessItem[]) => items.map((item) => item.name).join(", ");

/** What an auditor would ask about, as it stood when the pack was made. */
export function packGaps(pack: DemoPack, records: TrailRecord[]): Gap[] {
  const madeAt = Date.parse(pack.createdAt);
  const active = pack.items.filter((item) => item.status === "active");
  const checks: [items: AccessItem[], one: string, many: string, detail: string][] = [
    [
      pack.items.filter((item) => item.status === "new"),
      "agent not reviewed",
      "agents not reviewed",
      "Nobody has said whether these can be used",
    ],
    [
      active.filter((item) => !item.owner),
      "item has no owner",
      "items have no owner",
      "Nobody answers for these",
    ],
    [
      active.filter((item) => item.ownerHasLeft),
      "owner has left",
      "owners have left",
      "These need a new owner",
    ],
    [
      active.filter((item) => reviewState(item, madeAt) === "overdue"),
      "review overdue",
      "reviews overdue",
      "Each item is reviewed every 6 months",
    ],
  ];
  const gaps = checks.flatMap(([items, one, many, detail]) =>
    items.length > 0
      ? [
          {
            title: `${items.length} ${items.length === 1 ? one : many}`,
            detail: `${detail}: ${names(items)}.`,
          },
        ]
      : [],
  );
  const expired = records.filter(
    ({ result, approval }) => result === "pending" && approval?.status === "expired",
  ).length;
  if (expired > 0) {
    gaps.push({
      title: `${expired} ${expired === 1 ? "request" : "requests"} expired`,
      detail: "Nobody answered in time, so Auro refused the action.",
    });
  }
  return gaps;
}
