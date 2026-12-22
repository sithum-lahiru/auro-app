import { describe, expect, it } from "vitest";
import { validatePoliciesSearch } from "./search-params";

describe("validatePoliciesSearch", () => {
  it.each(["a", "privacy-act-starter", "0.pack_v2", "a".repeat(128)])("keeps the key %s", (key) => {
    expect(validatePoliciesSearch({ policy: key })).toEqual({ policy: key });
  });

  it.each([
    ["an empty key", ""],
    ["a key too long", "a".repeat(129)],
    ["a parent path", "../summary"],
    ["a slash", "a/b"],
    ["an upper-case letter", "Privacy"],
    ["a leading hyphen", "-a"],
    ["a number", 7],
    ["a list", ["a", "b"]],
  ])("drops %s", (_, policy) => {
    expect(validatePoliciesSearch({ policy })).toEqual({});
  });

  it("keeps the tab, the filters and the search text", () => {
    const search = { tab: "library", status: "off", source: "own", library: "added", q: "card" };
    expect(validatePoliciesSearch(search)).toEqual(search);
  });

  it("drops defaults, values the page doesn't have, and other params", () => {
    expect(
      validatePoliciesSearch({
        tab: "yours",
        status: "record-only",
        source: "all",
        library: "available",
        q: "",
        cursor: "c2",
      }),
    ).toEqual({});
  });

  it("reads a number typed as search text", () => {
    expect(validatePoliciesSearch({ q: 365 })).toEqual({ q: "365" });
  });
});
