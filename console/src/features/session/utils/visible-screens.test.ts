import { describe, expect, it } from "vitest";
import { screens } from "../constants/screens";
import { visibleScreens } from "./visible-screens";

function labels(roles: Parameters<typeof visibleScreens>[1]) {
  return visibleScreens(screens, roles).map((screen) => screen.label);
}

describe("visibleScreens", () => {
  it("keeps all six items, in order, for an admin", () => {
    expect(labels(["admin"])).toEqual([
      "Overview",
      "Access Control",
      "Audit Trail",
      "Policies",
      "Inventory",
      "Evidence",
    ]);
  });

  it("keeps only Access Control for an approver", () => {
    expect(labels(["approver"])).toEqual(["Access Control"]);
  });

  it("keeps nothing for a session with no role", () => {
    expect(labels([])).toEqual([]);
  });
});
