import { describe, expect, it } from "vitest";
import { didWhat } from "./did-what";

const files = { id: "r1", type: "data_source", displayName: "Applicant files" } as const;
const cases = { id: "r2", type: "system", displayName: "Case system" } as const;

describe("didWhat", () => {
  it("says an allowed action happened", () => {
    expect(didWhat({ kind: "decision", result: "allow", action: "export", resource: files })).toBe(
      "Exported Applicant files",
    );
  });

  it("says an allowed write happened, to a system", () => {
    expect(didWhat({ kind: "decision", result: "allow", action: "write", resource: cases })).toBe(
      "Wrote to Case system",
    );
  });

  it("says a blocked action was only tried", () => {
    expect(didWhat({ kind: "decision", result: "deny", action: "export", resource: files })).toBe(
      "Tried to export Applicant files",
    );
  });

  it("says a pending action was only asked for, writing to a system", () => {
    expect(didWhat({ kind: "decision", result: "pending", action: "write", resource: cases })).toBe(
      "Asked to write to Case system",
    );
  });

  it("keeps the past tense for a flagged observation, which already happened", () => {
    expect(
      didWhat({ kind: "observation", result: "deny", action: "export", resource: files }),
    ).toBe("Exported Applicant files");
  });

  it("names the action alone when there's no resource", () => {
    expect(didWhat({ kind: "decision", result: "deny", action: "invoke" })).toBe("Tried to invoke");
  });
});
