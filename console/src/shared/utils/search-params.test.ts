import { describe, expect, it } from "vitest";
import { droppedSearchParams, oneOf } from "./search-params";

const Colour = { red: "red", blue: "blue" } as const;

describe("oneOf", () => {
  it("returns a known value", () => {
    expect(oneOf(Colour, "red")).toBe("red");
  });

  it("is undefined for anything else", () => {
    expect(oneOf(Colour, "green")).toBeUndefined();
    expect(oneOf(Colour, 3)).toBeUndefined();
  });
});

describe("droppedSearchParams", () => {
  it("is true when validation dropped a param", () => {
    expect(
      droppedSearchParams({ result: "maybe", entryPoint: "hook" }, { entryPoint: "hook" }),
    ).toBe(true);
  });

  it("is false when every param was kept", () => {
    expect(droppedSearchParams({ entryPoint: "hook" }, { entryPoint: "hook" })).toBe(false);
  });
});
