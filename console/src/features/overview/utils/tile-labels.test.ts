import { describe, expect, it } from "vitest";
import { changeLabel, waitingAge } from "./tile-labels";

describe("changeLabel", () => {
  it("signs the change and rounds it to a whole percent", () => {
    expect(changeLabel(30, 24)).toBe("+25%");
    expect(changeLabel(18, 24)).toBe("−25%");
    expect(changeLabel(24, 24)).toBe("0%");
    expect(changeLabel(10, 3)).toBe("+233%");
  });

  it("gives no change with nothing yesterday", () => {
    expect(changeLabel(30, 0)).toBeUndefined();
  });
});

describe("waitingAge", () => {
  const clock = new Date("2026-11-25T14:00:00Z");

  it("reads in minutes, hours, then days", () => {
    expect(waitingAge("2026-11-25T13:59:30Z", clock)).toBe("under a minute");
    expect(waitingAge("2026-11-25T13:39:00Z", clock)).toBe("21 min");
    expect(waitingAge("2026-11-25T11:00:00Z", clock)).toBe("3 h");
    expect(waitingAge("2026-11-23T13:00:00Z", clock)).toBe("2 d");
  });

  it("says under a minute for a request stamped after the clock", () => {
    expect(waitingAge("2026-11-25T14:00:20Z", clock)).toBe("under a minute");
  });
});
