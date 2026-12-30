import { describe, expect, it } from "vitest";
import { chipTones } from "../../../shared/components/astryx/StatusFilter";
import { trailResultTones } from "../../../shared/constants/trail-labels";
import { resultTabs } from "./trail-tabs";

describe("resultTabs", () => {
  it("gives every tab its own colour", () => {
    expect(new Set(resultTabs.map(({ tone }) => chipTones[tone])).size).toBe(resultTabs.length);
  });

  it("gives a tab the colour of its results' chips", () => {
    for (const { value, tone } of resultTabs) {
      if (value !== "all") expect(chipTones[tone]).toBe(trailResultTones[value]);
    }
  });
});
