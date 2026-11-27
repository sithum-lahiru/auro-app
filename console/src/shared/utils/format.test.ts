import { describe, expect, it } from "vitest";
import { formatDate, formatExpiresIn, formatWaited } from "./format";

// A fixed clock, so each case says how far from it the time is.
const now = Date.UTC(2026, 10, 26, 9, 0);
const second = 1000;
const minute = 60 * second;
const hour = 60 * minute;
const day = 24 * hour;
const at = (offset: number) => new Date(now + offset).toISOString();

describe("formatWaited", () => {
  it.each([
    [30 * second, "just now"],
    [9 * minute, "9 min"],
    [59 * minute + 59 * second, "59 min"],
    [hour, "1 hr"],
    [3 * hour + 20 * minute, "3 hr"],
    [day, "yesterday"],
    [day + 23 * hour, "yesterday"],
    [2 * day + 5 * hour, "2 days"],
  ])("reads %d ms ago as %s", (ago, text) => {
    expect(formatWaited(at(-ago), now)).toBe(text);
  });

  it("reads a time ahead of this clock as just now", () => {
    expect(formatWaited(at(5 * minute), now)).toBe("just now");
  });
});

describe("formatExpiresIn", () => {
  it.each([
    [23 * hour, "Expires in 23 hours"],
    [21 * minute + 30 * second, "Expires in 21 minutes"],
    [minute, "Expires in 1 minute"],
    [30 * second, "Expires in under a minute"],
    [0, "Past its expiry"],
    [-5 * minute, "Past its expiry"],
  ])("reads %d ms ahead as %s", (ahead, text) => {
    expect(formatExpiresIn(at(ahead), now)).toBe(text);
  });
});

describe("formatDate", () => {
  // Vitest runs west of UTC (vitest.config.ts), where a local rendering is the day before.
  it("names the same day in every time zone", () => {
    const utc = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });

    expect(formatDate("2026-11-01")).toBe(utc.format(Date.UTC(2026, 10, 1)));
  });
});
