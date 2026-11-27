import { describe, expect, it } from "vitest";
import { recentTime } from "./recent-time";

// Vitest runs in America/Los_Angeles (vitest.config.ts): PST is UTC-8.
const now = new Date(2026, 10, 25, 14, 0);

describe("recentTime", () => {
  it("shows the time alone for a decision from today", () => {
    expect(recentTime("2026-11-25T18:51:00Z", now)).toBe("10:51 AM");
  });

  it("shows the day too for a decision from an earlier day", () => {
    expect(recentTime("2026-11-24T18:51:00Z", now)).toBe("Nov 24, 10:51 AM");
  });

  it("goes by the viewer's day, not UTC's", () => {
    // 05:00 UTC on the 25th is still the 24th in Los Angeles.
    expect(recentTime("2026-11-25T05:00:00Z", now)).toBe("Nov 24, 9:00 PM");
  });
});
