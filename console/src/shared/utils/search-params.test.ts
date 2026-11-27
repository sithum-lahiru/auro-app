import { describe, expect, it } from "vitest";
import { droppedSearchParams, oneOf, uuidOf } from "./search-params";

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

describe("uuidOf", () => {
  it("returns a UUID, in either case", () => {
    expect(uuidOf("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")).toBe(
      "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
    );
    expect(uuidOf("1A2B3C4D-5E6F-4A7B-8C9D-0E1F2A3B4C5D")).toBe(
      "1A2B3C4D-5E6F-4A7B-8C9D-0E1F2A3B4C5D",
    );
  });

  it("is undefined for anything else", () => {
    expect(uuidOf("not-a-uuid")).toBeUndefined();
    expect(uuidOf("1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d-extra")).toBeUndefined();
    expect(uuidOf(42)).toBeUndefined();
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
