import { describe, expect, it } from "vitest";
import { resultLabel } from "./result-label";

describe("resultLabel", () => {
  it("names a decision by what it did", () => {
    expect(resultLabel("decision", "allow").label).toBe("Allowed");
    expect(resultLabel("decision", "deny").label).toBe("Blocked");
    expect(resultLabel("decision", "pending").label).toBe("Sent for approval");
  });

  it("reads an observation's deny as Flagged, not Blocked", () => {
    expect(resultLabel("observation", "deny").label).toBe("Flagged");
    expect(resultLabel("observation", "allow").label).toBe("No issue");
  });
});
