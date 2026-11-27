import { describe, expect, it } from "vitest";
import { validateDecisionsSearch } from "./search-params";

const id = "0b7e6f3a-2c1d-4e5f-8a9b-1c2d3e4f5a6b";

describe("validateDecisionsSearch", () => {
  it("keeps known filters and a decision ID", () => {
    expect(validateDecisionsSearch({ entryPoint: "hook", result: "deny", decision: id })).toEqual({
      entryPoint: "hook",
      result: "deny",
      decision: id,
    });
  });

  it("drops a bad value, so it falls back to the default", () => {
    expect(validateDecisionsSearch({ result: "maybe", entryPoint: 3, decision: "x" })).toEqual({});
  });

  it("keeps a shorter range", () => {
    expect(validateDecisionsSearch({ range: "24h", result: "deny" })).toEqual({
      range: "24h",
      result: "deny",
    });
  });

  it("drops a bad range and the default one, so 30 days stays out of the URL", () => {
    expect(validateDecisionsSearch({ range: "2w" })).toEqual({});
    expect(validateDecisionsSearch({ range: "30d" })).toEqual({});
    expect(validateDecisionsSearch({ range: "2026-11-01" })).toEqual({});
  });

  it("never keeps a cursor", () => {
    expect(validateDecisionsSearch({ cursor: "abc" })).toEqual({});
  });
});
