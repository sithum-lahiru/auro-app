import { describe, expect, it } from "vitest";
import { validateAccessSearch } from "./search-params";

describe("validateAccessSearch", () => {
  it("keeps the values the page has", () => {
    const search = {
      tab: "approvals",
      status: "blocked",
      request: "denied",
      kind: "servers",
      q: "case",
      open: "case-system",
    };
    expect(validateAccessSearch(search)).toEqual(search);
  });

  it("drops defaults and anything it doesn't know", () => {
    expect(
      validateAccessSearch({
        tab: "permissions",
        status: "new",
        request: "waiting",
        kind: "all",
        q: "",
        open: "<script>",
        extra: "1",
      }),
    ).toEqual({});
  });

  it("reads a search for a number as text", () => {
    expect(validateAccessSearch({ q: 365 })).toEqual({ q: "365" });
  });
});
