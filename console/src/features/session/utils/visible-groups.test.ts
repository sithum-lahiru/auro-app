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
  it("keeps all four groups and fifteen items for an admin", () => {
    expect(labels(["admin"])).toEqual([
      ["Platform", ["Overview", "Insights", "Approvals", "Requests", "Audit trail", "Assist"]],
      ["Govern", ["Policies", "Rules", "Models"]],
      ["Catalogue", ["Catalogue", "Agents and MCP", "Microsoft", "Vendor drift"]],
      ["Spend and proof", ["Costs and keys", "Evidence"]],
    ]);
  });

  it("keeps only Platform's Approvals for an approver, and drops the empty groups", () => {
    expect(labels(["approver"])).toEqual([["Platform", ["Approvals"]]]);
  });

  it("keeps nothing for a session with no role", () => {
    expect(labels([])).toEqual([]);
  });
});
