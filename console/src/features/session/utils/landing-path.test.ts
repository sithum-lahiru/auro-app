import { describe, expect, it } from "vitest";
import { landingPath } from "./landing-path";

describe("landingPath", () => {
  it("sends an approver with no other role to the inbox", () => {
    expect(landingPath(["approver"])).toBe("/approvals");
  });

  it("sends everyone else to the Overview", () => {
    expect(landingPath(["admin"])).toBe("/overview");
    expect(landingPath(["auditor"])).toBe("/overview");
    expect(landingPath(["approver", "auditor"])).toBe("/overview");
    expect(landingPath([])).toBe("/overview");
  });
});
