import { describe, expect, it } from "vitest";
import { validateOverviewSearch } from "./search-params";

const id = "0b7e6f3a-2c1d-4e5f-8a9b-1c2d3e4f5a6b";

describe("validateOverviewSearch", () => {
  it("keeps an approval ID", () => {
    expect(validateOverviewSearch({ approval: id })).toEqual({ approval: id });
  });

  it("drops a bad ID and anything else", () => {
    expect(validateOverviewSearch({ approval: "not-a-uuid", tab: "decided" })).toEqual({});
  });
});
