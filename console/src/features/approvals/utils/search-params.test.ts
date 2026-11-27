import { describe, expect, it } from "vitest";
import { validateApprovalsSearch } from "./search-params";

describe("validateApprovalsSearch", () => {
  it.each(["decided", "all"])("keeps the %s tab", (tab) => {
    expect(validateApprovalsSearch({ tab })).toEqual({ tab });
  });

  it("drops Waiting, the default, so the inbox's URL stays plain", () => {
    expect(validateApprovalsSearch({ tab: "waiting" })).toEqual({});
  });

  it("drops a bad tab and a cursor", () => {
    expect(validateApprovalsSearch({ tab: "maybe", cursor: "abc" })).toEqual({});
  });

  it("drops an old status, which the tabs replaced", () => {
    expect(validateApprovalsSearch({ status: "approved" })).toEqual({});
  });

  it("keeps an open approval's id beside the tab", () => {
    const approval = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d";

    expect(validateApprovalsSearch({ tab: "decided", approval })).toEqual({
      tab: "decided",
      approval,
    });
  });

  it("drops an approval id that isn't a UUID", () => {
    expect(validateApprovalsSearch({ approval: "not-a-uuid" })).toEqual({});
  });
});
