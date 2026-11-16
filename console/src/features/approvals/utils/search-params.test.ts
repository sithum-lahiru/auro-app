import { describe, expect, it } from "vitest";
import { validateApprovalsSearch } from "./search-params";

describe("validateApprovalsSearch", () => {
  it("keeps a status other than pending", () => {
    expect(validateApprovalsSearch({ status: "approved" })).toEqual({ status: "approved" });
  });

  it("drops pending, the default, so the inbox's URL stays plain", () => {
    expect(validateApprovalsSearch({ status: "pending" })).toEqual({});
  });

  it("drops a bad value and a cursor", () => {
    expect(validateApprovalsSearch({ status: "maybe", cursor: "abc" })).toEqual({});
  });
});
