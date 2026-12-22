import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import {
  formatDate,
  formatDay,
  formatExpiresIn,
  formatRecent,
  formatSpan,
  formatTime,
} from "./format";

// Local times, in the suite's own zone (vitest.config.ts), as a viewer sees them.
const local = (y: number, month: number, d: number, h: number, m: number, s = 0) =>
  new Date(y, month - 1, d, h, m, s);
const iso = (date: Date) => date.toISOString();

const second = 1000;
const minute = 60 * second;
const hour = 60 * minute;
const day = 24 * hour;

describe("formatTime", () => {
  const now = local(2026, 11, 30, 12, 0);

  it.each([
    [local(2026, 11, 24, 10, 39), "24 Nov, 10:39"],
    [local(2026, 11, 28, 9, 26), "28 Nov, 09:26"],
    [local(2026, 11, 28, 14, 2), "28 Nov, 14:02"],
    [local(2026, 1, 1, 0, 0), "1 Jan, 00:00"],
    [local(2025, 11, 24, 14, 2), "24 Nov 2025, 14:02"],
  ])("writes %s as %s on 30 Nov 2026", (at, text) => {
    expect(formatTime(iso(at), now)).toBe(text);
  });

  it("gives the old year once the year turns", () => {
    const newYear = local(2027, 1, 1, 0, 5);

    expect(formatTime(iso(local(2026, 12, 31, 23, 50)), newYear)).toBe("31 Dec 2026, 23:50");
    expect(formatTime(iso(local(2027, 1, 1, 0, 1)), newYear)).toBe("1 Jan, 00:01");
  });
});

describe("formatRecent", () => {
  const now = local(2026, 11, 30, 12, 0);

  it.each([
    [local(2026, 11, 30, 9, 26), "09:26"],
    [local(2026, 11, 30, 0, 0), "00:00"],
    [local(2026, 11, 29, 23, 59), "29 Nov, 23:59"],
    [local(2026, 11, 28, 14, 2), "28 Nov, 14:02"],
  ])("writes %s as %s at noon on 30 Nov", (at, text) => {
    expect(formatRecent(iso(at), now)).toBe(text);
  });

  it("gives the year for last night once the year turns", () => {
    expect(formatRecent(iso(local(2026, 12, 31, 23, 50)), local(2027, 1, 1, 0, 5))).toBe(
      "31 Dec 2026, 23:50",
    );
  });

  it("goes by the viewer's day, not UTC's", () => {
    // 05:00 UTC on the 25th is still 21:00 on the 24th in the suite's zone.
    expect(formatRecent("2026-11-25T05:00:00Z", local(2026, 11, 25, 14, 0))).toBe("24 Nov, 21:00");
  });
});

describe("formatSpan", () => {
  const start = local(2026, 11, 24, 10, 39);
  const endingAfter = (ms: number) => iso(new Date(start.getTime() + ms));

  it.each([
    [30 * second, "<1 min"],
    [9 * minute, "9 min"],
    [59 * minute + 59 * second, "59 min"],
    [90 * minute, "1 hr"],
    [3 * hour + 20 * minute, "3 hr"],
    [day, "1 day"],
    [day + 23 * hour, "1 day"],
    [50 * hour, "2 days"],
  ])("reads a span of %d ms as %s", (ms, text) => {
    expect(formatSpan(iso(start), endingAfter(ms))).toBe(text);
  });

  it("reads an end before the start, from clock skew, as <1 min", () => {
    expect(formatSpan(iso(start), endingAfter(-5 * minute))).toBe("<1 min");
  });

  it("runs to now with no end", () => {
    expect(formatSpan(iso(start), undefined, start.getTime() + 9 * minute)).toBe("9 min");
  });
});

describe("formatExpiresIn", () => {
  const now = local(2026, 11, 26, 9, 0).getTime();
  const at = (offset: number) => iso(new Date(now + offset));

  it.each([
    [2 * day + hour, "Expires in 2 days"],
    [day, "Expires in 1 day"],
    [23 * hour, "Expires in 23 hours"],
    [hour, "Expires in 1 hour"],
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
  // The suite runs west of UTC, where a local reading would be the day before.
  it("names the same day in every time zone", () => {
    expect(formatDate("2026-11-01")).toBe("1 Nov 2026");
    expect(formatDate("2026-11-30")).toBe("30 Nov 2026");
  });
});

describe("formatDay", () => {
  // The suite runs west of UTC, where a late evening is already the next day in UTC.
  it("names the viewer's own day", () => {
    expect(formatDay(iso(local(2026, 11, 1, 23, 30)))).toBe("1 Nov 2026");
    expect(formatDay(iso(local(2026, 11, 2, 0, 5)))).toBe("2 Nov 2026");
  });
});

/**
 * An Intl whose formats, given no locale, take `locale`, as a browser set to it
 * does. A helper that leaned on the browser's locale would change under it.
 */
function intlAt(locale: string): typeof Intl {
  // A function, not an arrow, because it's called with new, as Intl's formats are.
  function defaulting(Format: typeof Intl.DateTimeFormat | typeof Intl.NumberFormat) {
    function Defaulting(locales?: Intl.LocalesArgument, options?: object) {
      return Reflect.construct(Format, [locales ?? locale, options]);
    }
    return Defaulting;
  }
  return Object.assign(Object.create(Intl), {
    DateTimeFormat: defaulting(Intl.DateTimeFormat),
    NumberFormat: defaulting(Intl.NumberFormat),
  });
}

describe.each(["en-GB", "en-US", "fr"])("in a browser set to %s", (locale) => {
  let format: typeof import("./format");
  const now = local(2026, 11, 30, 12, 0);

  beforeAll(async () => {
    vi.stubGlobal("Intl", intlAt(locale));
    vi.resetModules();
    format = await import("./format");
  });
  afterAll(() => {
    vi.unstubAllGlobals();
  });

  it("is a browser at that locale", () => {
    expect(new Intl.DateTimeFormat().resolvedOptions().locale).toBe(locale);
    expect(new Intl.NumberFormat().resolvedOptions().locale).toBe(locale);
  });

  it("writes every time in the console's own forms", () => {
    const asked = local(2026, 11, 30, 11, 51);

    expect(format.formatSpan(iso(asked), undefined, now.getTime())).toBe("9 min");
    expect(format.formatSpan(iso(local(2026, 11, 30, 9, 0)), undefined, now.getTime())).toBe(
      "3 hr",
    );
    expect(format.formatRecent(iso(local(2026, 11, 30, 14, 2)), now)).toBe("14:02");
    expect(format.formatRecent(iso(local(2026, 11, 28, 9, 26)), now)).toBe("28 Nov, 09:26");
    expect(format.formatTime(iso(local(2026, 11, 24, 10, 39)), now)).toBe("24 Nov, 10:39");
    expect(format.formatExpiresIn(iso(local(2026, 12, 1, 11, 0)), now.getTime())).toBe(
      "Expires in 23 hours",
    );
    expect(format.formatDate("2026-11-01")).toBe("1 Nov 2026");
  });
});
