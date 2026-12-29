import { describe, expect, it } from "vitest";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { reviewState } from "../../../shared/utils/review";
import { canReach, modelOf } from "./describe";
import { exportText } from "./export-file";
import { hasStatus } from "./review";
import { validateInventorySearch } from "./search-params";

const agent: AccessItem = {
  id: "a",
  name: "Intake agent",
  kind: "agent",
  platform: "In-house",
  status: "active",
  createdBy: "Paige Nelson",
  grants: ["models:Model Y"],
  history: [],
};
const now = Date.parse("2026-07-01T12:00:00Z");

describe("reviews", () => {
  it.each([
    ["2025-12-20T12:00:00Z", "overdue"],
    ["2026-01-15T12:00:00Z", "soon"],
    ["2026-05-01T12:00:00Z", "later"],
    [undefined, "later"],
  ])("puts a last review of %s at %s", (lastReviewed, state) => {
    expect(reviewState({ ...agent, lastReviewed }, now)).toBe(state);
  });

  it("counts only an approved item as overdue", () => {
    const late = { ...agent, lastReviewed: "2025-01-01T12:00:00Z" };
    expect(hasStatus(late, "overdue", now)).toBe(true);
    expect(hasStatus(late, "approved", now)).toBe(true);
    expect(hasStatus({ ...late, status: "blocked" }, "overdue", now)).toBe(false);
  });
});

describe("what an agent uses", () => {
  it("keeps its model apart from what it can reach", () => {
    expect(modelOf(agent)).toBe("Model Y");
    expect(canReach(agent, [agent])).toBe("Nothing through Auro");
  });

  it("says when a vendor's platform doesn't tell Auro", () => {
    const vendor: AccessItem = { ...agent, kind: "vendor_agent", grants: [] };
    expect(modelOf(vendor)).toBe("Not known yet");
    expect(canReach(vendor, [vendor])).toBe("Not known yet");
  });
});

describe("exportText", () => {
  it("quotes CSV cells, and stops a name from running as a formula", () => {
    const text = exportText("csv", [{ ...agent, name: '=HYPERLINK("x")' }], []);
    const [heading, line] = text.split("\r\n");
    expect(heading).toMatch(/^"Name","Type","Platform"/);
    expect(line).toMatch(/^"'=HYPERLINK\(""x""\)","Agent","In-house"/);
  });

  it("keeps a bar in a name from splitting a Markdown cell", () => {
    const [heading, rule, line] = exportText("md", [{ ...agent, name: "a|b" }], []).split("\n");
    expect(heading).toMatch(/^\| Name \| Type/);
    expect(rule).toMatch(/^\| --- \|/);
    expect(line).toMatch(/^\| a\\\|b \| Agent/);
  });
});

describe("validateInventorySearch", () => {
  it("leaves out defaults and bad values", () => {
    expect(
      validateInventorySearch({ tab: "agents", status: "approved", platform: "x", open: "../a" }),
    ).toEqual({});
    expect(validateInventorySearch({ tab: "servers", status: "soon", q: 365 })).toEqual({
      tab: "servers",
      status: "soon",
      q: "365",
    });
  });
});
