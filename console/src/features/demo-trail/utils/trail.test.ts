import { describe, expect, it } from "vitest";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { trailRows } from "./export-trail";
import { filterTrail } from "./filter-trail";
import { validateTrailSearch } from "./search-params";

const now = Date.parse("2026-12-30T05:00:00Z");
const record: TrailRecord = {
  id: "0a1b2c3d",
  at: "2026-12-30T04:30:00.000Z",
  entry: "gateway",
  agent: "Intake agent",
  person: "Sam Oakley",
  did: "Search cases",
  result: "allowed",
  reason: "Allowed in Access Control",
};
const old = { ...record, id: "ffffffff", at: "2026-06-30T04:30:00.000Z" };

describe("filterTrail", () => {
  it("keeps what's in the time range and entry point, by agent or person", () => {
    const find = (q: string, more = {}) =>
      filterTrail([record, old], { q, range: "30d", ...more }, now).map(({ id }) => id);
    expect(find("sam")).toEqual(["0a1b2c3d"]);
    expect(find("", { range: "1y" })).toHaveLength(2);
    expect(find("", { entry: "hook" })).toEqual([]);
  });

  it("finds a pasted ID whatever the other filters say", () => {
    expect(
      filterTrail([record, old], { q: " FFFFFFFF ", range: "1h", entry: "hook" }, now),
    ).toEqual([old]);
  });
});

it("exports times in UTC, and a value for each column", () => {
  const [row] = trailRows([record], []);
  expect(row).toHaveLength(13);
  expect(row?.[1]).toBe("2026-12-30 04:30:00");
});

it("keeps only the filters the page has", () => {
  expect(
    validateTrailSearch({ result: "blocked", range: "30d", entry: "x", q: 12, record: "zz" }),
  ).toEqual({ result: "blocked", q: "12" });
  // Each of the table's tabs belongs to one of the page's.
  expect(validateTrailSearch({ tab: "pending", result: "blocked", answer: "denied" })).toEqual({
    tab: "pending",
    answer: "denied",
  });
  expect(validateTrailSearch({ tab: "all", answer: "denied" })).toEqual({});
  expect(validateTrailSearch({ tab: "flagged", result: "blocked" })).toEqual({ tab: "flagged" });
});
