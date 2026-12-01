import { describe, expect, it } from "vitest";
import { changeLabel } from "./tile-labels";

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
