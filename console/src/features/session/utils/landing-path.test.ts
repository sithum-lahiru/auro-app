import { describe, expect, it } from "vitest";
import { landingPath } from "./landing-path";

describe("landingPath", () => {
  it("sends an approver with no other role to the inbox", () => {
    expect(landingPath(["approver"])).toBe("/approvals");
  });

  it("sends everyone else to decisions", () => {
    expect(landingPath(["admin"])).toBe("/decisions");
    expect(landingPath(["approver", "auditor"])).toBe("/decisions");
    expect(landingPath([])).toBe("/decisions");
  });
});
