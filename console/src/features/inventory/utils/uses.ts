import type { AccessItem } from "../../../shared/services/access/access-types";
import type { Use } from "../../../shared/services/demo/usage";

export type UseSummary = {
  count: number;
  isAllRefused: boolean;
  /** Who used it, most first. */
  people: { name: string; count: number }[];
};

const day = 24 * 60 * 60_000;

/** Who used an item in the last so many days, and how often. */
export function usesIn(uses: Use[], days: number, now = Date.now()): UseSummary {
  const since = new Date(now - days * day).toISOString();
  const recent = uses.filter((use) => use.at >= since);
  const counts = new Map<string, number>();
  for (const { person } of recent) {
    if (person) counts.set(person, (counts.get(person) ?? 0) + 1);
  }
  return {
    count: recent.length,
    isAllRefused: recent.length > 0 && recent.every((use) => use.isRefused),
    people: Array.from(counts, ([name, count]) => ({ name, count })).sort(
      (a, b) => b.count - a.count || a.name.localeCompare(b.name),
    ),
  };
}

/** An item whose numbers are counted from its uses, when there are any, so every page agrees. */
export function withUses(item: AccessItem, uses: Use[] = [], now = Date.now()): AccessItem {
  const last = uses[0];
  if (!last || item.status === "new") return item;
  const { count, people } = usesIn(uses, 30, now);
  return { ...item, usage: { people: people.length, runs: count, lastAt: last.at } };
}
