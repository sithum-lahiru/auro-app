import { describe, expect, it } from "vitest";
import { formatDate } from "./format";

describe("formatDate", () => {
  // Vitest runs west of UTC (vitest.config.ts), where a local rendering is the day before.
  it("names the same day in every time zone", () => {
    const utc = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });

    expect(formatDate("2026-11-01")).toBe(utc.format(Date.UTC(2026, 10, 1)));
  });
});
