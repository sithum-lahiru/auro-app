import { expect, it } from "vitest";
import { usesIn, withUses } from "./uses";

const now = Date.parse("2026-12-30T05:00:00Z");
const use = (days: number, person?: string, isRefused = false) => ({
  at: new Date(now - days * 24 * 60 * 60_000).toISOString(),
  ...(person ? { person } : {}),
  isRefused,
});

it("counts a period's people, most first, and uses with nobody behind them", () => {
  const uses = [use(1, "Sam"), use(2, "Adam"), use(3, "Adam"), use(4), use(20, "Laura")];
  expect(usesIn(uses, 7, now)).toEqual({
    count: 4,
    isAllRefused: false,
    people: [
      { name: "Adam", count: 2 },
      { name: "Sam", count: 1 },
    ],
  });
  expect(usesIn(uses, 30, now).people).toHaveLength(3);
  expect(usesIn([use(1, undefined, true)], 7, now).isAllRefused).toBe(true);
});

it("leaves an item with no uses as it is", () => {
  const item = {
    id: "a",
    name: "A",
    kind: "agent",
    platform: "In-house",
    status: "active",
    createdBy: "Megan Carter",
    usage: { people: 3, runs: 8, lastAt: "2026-12-11T05:00:00Z" },
    grants: [],
    history: [],
  } as const;
  expect(withUses({ ...item, grants: [], history: [] }).usage).toEqual(item.usage);
  const counted = withUses({ ...item, grants: [], history: [] }, [use(1, "Sam")], now);
  expect(counted.usage).toMatchObject({ people: 1, runs: 1 });
});
