import { describe, expect, it } from "vitest";
import { versionLabel } from "./version-label";

describe("versionLabel", () => {
  it.each([
    ["14", "14", "v14 · base v14"],
    ["3", undefined, "v3"],
    [undefined, "2", "base v2"],
    [undefined, undefined, "—"],
    ["", "", "—"],
  ])("reads version %s and base %s as %s", (version, base, label) => {
    expect(versionLabel(version, base)).toBe(label);
  });
});
