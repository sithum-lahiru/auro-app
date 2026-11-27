import { describe, expect, it } from "vitest";
import { todaySpan, yesterdaySpan } from "./summary-spans";

// Vitest runs in America/Los_Angeles (vitest.config.ts), so these are local
// times there. ISO strings are UTC: PST is UTC-8, PDT is UTC-7.
const at = (month: number, day: number, h: number, m: number, s: number) =>
  new Date(2026, month - 1, day, h, m, s);

describe("todaySpan and yesterdaySpan", () => {
  it("round a clock a few seconds into a minute up to the next one", () => {
    const clock = at(11, 25, 13, 59, 30);

    expect(todaySpan(clock)).toEqual({
      from: "2026-11-25T08:00:00.000Z",
      to: "2026-11-25T22:00:00.000Z",
    });
    expect(yesterdaySpan(clock)).toEqual({
      from: "2026-11-24T08:00:00.000Z",
      to: "2026-11-24T22:00:00.000Z",
    });
  });

  it("keep the end after the start just after midnight", () => {
    const clock = at(11, 25, 0, 0, 30);

    expect(todaySpan(clock)).toEqual({
      from: "2026-11-25T08:00:00.000Z",
      to: "2026-11-25T08:01:00.000Z",
    });
    expect(yesterdaySpan(clock)).toEqual({
      from: "2026-11-24T08:00:00.000Z",
      to: "2026-11-24T08:01:00.000Z",
    });
  });

  it("run today to the next midnight just before it, not from it", () => {
    const clock = at(11, 25, 23, 59, 30);

    expect(todaySpan(clock)).toEqual({
      from: "2026-11-25T08:00:00.000Z",
      to: "2026-11-26T08:00:00.000Z",
    });
    expect(yesterdaySpan(clock)).toEqual({
      from: "2026-11-24T08:00:00.000Z",
      to: "2026-11-25T08:00:00.000Z",
    });
  });

  it("keep midnight to midnight on the day the clocks go forward", () => {
    // 8 March 2026 is 23 hours long in Los Angeles: 00:00 is PST, 14:01 is PDT.
    const clock = at(3, 8, 14, 0, 10);

    expect(todaySpan(clock)).toEqual({
      from: "2026-03-08T08:00:00.000Z",
      to: "2026-03-08T21:01:00.000Z",
    });
    expect(yesterdaySpan(clock)).toEqual({
      from: "2026-03-07T08:00:00.000Z",
      to: "2026-03-07T22:01:00.000Z",
    });
  });

  it("end yesterday at the same time of day the day after the clocks change", () => {
    const clock = at(3, 9, 14, 0, 10);

    expect(yesterdaySpan(clock)).toEqual({
      from: "2026-03-08T08:00:00.000Z",
      to: "2026-03-08T21:01:00.000Z",
    });
  });
});
