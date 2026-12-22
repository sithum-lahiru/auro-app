import { describe, expect, it } from "vitest";
import { screenGroups } from "../constants/screens";
import { visibleGroups } from "./visible-groups";

function labels(roles: Parameters<typeof visibleGroups>[1]) {
  return visibleGroups(screenGroups, roles).map((group) => [
    group.label,
    group.screens.map((screen) => screen.label),
  ]);
}

describe("visibleGroups", () => {
  it("keeps all four groups and six items for an admin", () => {
    expect(labels(["admin"])).toEqual([
      ["Platform", ["Overview", "Access control", "Audit trail"]],
      ["Govern", ["Policies"]],
      ["Catalogue", ["Inventory"]],
      ["Spend and proof", ["Evidence"]],
    ]);
  });

  it("keeps only Access control for an approver, and drops the empty groups", () => {
    expect(labels(["approver"])).toEqual([["Platform", ["Access control"]]]);
  });

  it("keeps nothing for a session with no role", () => {
    expect(labels([])).toEqual([]);
  });
});
