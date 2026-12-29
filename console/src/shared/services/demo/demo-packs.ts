import type { AccessItem } from "../access/access-types";
import type { DemoPolicy } from "./policy-types";
import type { DemoPack } from "./trail-types";

// The made-up evidence packs. Their days are plain UTC dates.

/** A day `months` from this month, by its number. 0 is the last day of the month before. */
function monthDay(now: number, months: number, date: number) {
  const today = new Date(now);
  return new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth() + months, date));
}
const plain = (date: Date) => date.toISOString().slice(0, 10);

/** The inventory as it was: only what Auro had found by then. */
function itemsAt(items: AccessItem[], at: string) {
  return items.filter((item) => !item.found || item.found.at <= at);
}

/** The policies there were by then, without later changes to their history. */
function policiesAt(policies: DemoPolicy[], at: string) {
  return policies.flatMap((policy) => {
    const history = policy.history.filter((change) => change.at <= at);
    return history.length > 0 ? [{ ...policy, history }] : [];
  });
}

export function demoPacks(items: AccessItem[], policies: DemoPolicy[], now = Date.now()) {
  const pack = (
    id: string,
    [first, last]: [first: number, last: number],
    created: Date,
    createdBy: string,
    rest: Partial<DemoPack> = {},
  ): DemoPack => {
    const createdAt = created.toISOString();
    return {
      id,
      from: plain(monthDay(now, first, 1)),
      to: plain(monthDay(now, last + 1, 0)),
      createdAt,
      createdBy,
      status: "ready",
      items: itemsAt(items, createdAt),
      policies: policiesAt(policies, createdAt),
      ...rest,
    };
  };
  const on = (months: number, date: number, hours: number) =>
    new Date(monthDay(now, months, date).getTime() + hours * 60 * 60_000);
  return [
    pack("pack-4", [-1, -1], on(0, 2, 15.7), "Megan Carter", {
      policy: { id: "case-updates-need-approval", name: "Case updates need approval" },
    }),
    pack("pack-3", [-3, -1], on(0, 1, 14.2), "Megan Carter"),
    pack("pack-2", [-2, -2], on(-1, 3, 16.3), "Megan Carter", { status: "failed" }),
    pack("pack-1", [-6, -4], on(-3, 1, 14.1), "Megan Carter"),
  ];
}
