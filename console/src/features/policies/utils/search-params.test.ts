import { describe, expect, it } from "vitest";
import { validatePoliciesSearch } from "./search-params";

describe("validatePoliciesSearch", () => {
  it("keeps a key", () => {
    expect(validatePoliciesSearch({ policy: "privacy-act-starter" })).toEqual({
      policy: "privacy-act-starter",
    });
    expect(validatePoliciesSearch({ policy: "a".repeat(128) })).toEqual({
      policy: "a".repeat(128),
    });
  });

  it.each([
    ["empty", ""],
    ["129 characters", "a".repeat(129)],
    ["a parent path", "../summary"],
    ["a decoded parent path", "../decisions"],
    ["a leading dot", ".hidden"],
    ["upper case", "Privacy"],
    ["a slash", "a/b"],
    ["a number", 42],
  ])("drops %s", (_, policy) => {
    expect(validatePoliciesSearch({ policy })).toEqual({});
  });

  it("drops params it doesn't know", () => {
    expect(validatePoliciesSearch({ cursor: "c2" })).toEqual({});
  });
});
