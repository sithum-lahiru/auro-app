import { describe, expect, it } from "vitest";
import { applyChange, canChangeAccess, canDecideRequest, countWaiting } from "./access-rules";
import type { AccessChange, AccessState, Actor, ServerDraft } from "./access-types";
import { demoState } from "./demo-data";

const now = new Date("2026-12-22T10:00:00Z");
const maya: Actor = { name: "Maya Chen", roles: ["admin"] };
const jordan: Actor = { name: "Jordan Blake", roles: ["approver"] };
const priya: Actor = { name: "Priya Nair", roles: ["auditor"] };

const start = () => demoState(now.getTime());
const change = (one: AccessChange, actor = maya, state = start()) =>
  applyChange(state, one, actor, now);

function item(state: AccessState, id: string) {
  const found = state.items.find((one) => one.id === id);
  if (!found) throw new Error(`no ${id}`);
  return found;
}
function request(state: AccessState, id: string) {
  const found = state.requests.find((one) => one.id === id);
  if (!found) throw new Error(`no ${id}`);
  return found;
}

const documents: ServerDraft = {
  name: "Policy documents",
  url: "https://documents.northwind.example/mcp",
  signIn: "None",
  headerName: "",
  owner: "Lena Ortiz",
  country: "Canada",
};

describe("who can change access", () => {
  it("lets admins and approvers, and not auditors or people with no role", () => {
    expect(canChangeAccess(["admin"])).toBe(true);
    expect(canChangeAccess(["approver"])).toBe(true);
    expect(canChangeAccess(["auditor"])).toBe(false);
    expect(canChangeAccess([])).toBe(false);
  });

  it.each<AccessChange>([
    {
      type: "approve",
      ids: ["finance-faq-bot"],
      owners: { "finance-faq-bot": "Sam Okafor" },
      grants: [],
    },
    { type: "stop", ids: ["intake-agent"], reason: "No" },
    { type: "unblock", id: "rent-estimator" },
    { type: "set-grants", id: "intake-agent", grants: [] },
    { type: "set-owner", id: "intake-agent", owner: "Sam Okafor" },
    { type: "decide", id: "request-2", decision: "approved" },
    { type: "add-server", id: "s1", draft: documents, tools: [{ name: "Read", data: "Public" }] },
    { type: "edit-server", id: "case-system", draft: documents, tools: [], keyReplaced: false },
  ])("refuses an auditor's $type", (one) => {
    expect(() => change(one, priya)).toThrow("Your role can read access, but not change it.");
  });
});

describe("approve", () => {
  it("records the owner, the tools and the note, and leaves the old state alone", () => {
    const before = start();
    const after = change(
      {
        type: "approve",
        ids: ["doc-scan-client"],
        owners: { "doc-scan-client": "Sam Okafor" },
        grants: ["models:Model Y"],
        note: " Checked. ",
      },
      maya,
      before,
    );
    expect(item(after, "doc-scan-client")).toMatchObject({
      status: "active",
      owner: "Sam Okafor",
      grants: ["models:Model Y"],
    });
    expect(item(after, "doc-scan-client").history[0]).toMatchObject({
      what: "Approved, with Model Y",
      who: "Maya Chen",
      why: "Checked.",
    });
    expect(item(before, "doc-scan-client").status).toBe("new");
  });

  it("gives several approved together no tools", () => {
    const ids = ["finance-faq-bot", "renewals-helper"];
    const after = change({
      type: "approve",
      ids,
      owners: { "finance-faq-bot": "Sam Okafor", "renewals-helper": "Lena Ortiz" },
      grants: ["models:Model Y"],
    });
    for (const id of ids) expect(item(after, id)).toMatchObject({ status: "active", grants: [] });
  });

  it("needs an owner for each one, and changes none if one is missing", () => {
    expect(() =>
      change({
        type: "approve",
        ids: ["finance-faq-bot", "renewals-helper"],
        owners: { "finance-faq-bot": "Sam Okafor" },
        grants: [],
      }),
    ).toThrow("Renewals helper needs an owner.");
  });

  it("refuses one that's already approved, or blocked with an owner", () => {
    for (const id of ["intake-agent", "rent-estimator"]) {
      expect(() =>
        change({ type: "approve", ids: [id], owners: { [id]: "Maya Chen" }, grants: [] }),
      ).toThrow("has already been reviewed.");
    }
  });
});

describe("stop and unblock", () => {
  it("calls it a rejection for a new agent, and a block for an approved one", () => {
    const after = change({ type: "stop", ids: ["finance-faq-bot", "intake-agent"], reason: "Why" });
    expect(item(after, "finance-faq-bot").history[0]?.what).toBe("Rejected");
    expect(item(after, "intake-agent").history[0]?.what).toBe("Blocked");
  });

  it("needs a reason", () => {
    expect(() => change({ type: "stop", ids: ["intake-agent"], reason: "  " })).toThrow(
      "Give a reason.",
    );
  });

  it("gives back the access it had", () => {
    const after = change({ type: "unblock", id: "rent-estimator" });
    expect(item(after, "rent-estimator")).toMatchObject({
      status: "active",
      grants: ["models:Model X"],
    });
  });

  it("sends a rejected agent back through approval, since it has no owner", () => {
    const rejected = change({ type: "stop", ids: ["finance-faq-bot"], reason: "Why" });
    expect(() => change({ type: "unblock", id: "finance-faq-bot" }, maya, rejected)).toThrow(
      "needs an owner first.",
    );
    const approved = change(
      {
        type: "approve",
        ids: ["finance-faq-bot"],
        owners: { "finance-faq-bot": "Sam Okafor" },
        grants: [],
      },
      maya,
      rejected,
    );
    expect(item(approved, "finance-faq-bot").status).toBe("active");
  });
});

describe("tools and owner", () => {
  it("records what was allowed and what was removed", () => {
    const after = change({
      type: "set-grants",
      id: "intake-agent",
      grants: ["models:Model X", "case-system:Search cases", "case-system:Update a case"],
    });
    expect(item(after, "intake-agent").history[0]?.what).toBe(
      "Access changed: allowed Model X; removed Model Y",
    );
  });

  it("records nothing when nothing changed", () => {
    const before = start();
    const { grants } = item(before, "intake-agent");
    expect(change({ type: "set-grants", id: "intake-agent", grants }, maya, before)).toBe(before);
  });

  it("refuses new tools for a blocked agent", () => {
    expect(() =>
      change({ type: "set-grants", id: "rent-estimator", grants: ["models:Model Y"] }),
    ).toThrow("Rent estimator isn't approved.");
  });

  it("clears the warning once an owner who left is replaced", () => {
    const after = change({ type: "set-owner", id: "repairs-triage", owner: "Sam Okafor" });
    expect(item(after, "repairs-triage")).toMatchObject({
      owner: "Sam Okafor",
      ownerHasLeft: false,
    });
  });
});

describe("decide", () => {
  it("lets only a person it was sent to decide, whatever their role", () => {
    expect(canDecideRequest(request(start(), "request-1"), jordan, now)).toBe(true);
    expect(canDecideRequest(request(start(), "request-1"), maya, now)).toBe(false);
    expect(() => change({ type: "decide", id: "request-1", decision: "approved" })).toThrow(
      "You can't decide this request.",
    );
  });

  it("refuses an auditor, even one it was sent to", () => {
    const one = { ...request(start(), "request-1"), askedOf: ["Priya Nair"] };
    expect(canDecideRequest(one, priya, now)).toBe(false);
  });

  it("records who decided, and can't be decided twice", () => {
    const after = change({ type: "decide", id: "request-2", decision: "denied" }, jordan);
    expect(request(after, "request-2")).toMatchObject({
      status: "denied",
      decidedBy: "Jordan Blake",
    });
    expect(() =>
      change({ type: "decide", id: "request-2", decision: "approved" }, jordan, after),
    ).toThrow("You can't decide this request.");
  });

  it("refuses one past its expiry", () => {
    const late = new Date(now.getTime() + 25 * 3_600_000);
    expect(canDecideRequest(request(start(), "request-1"), jordan, late)).toBe(false);
  });
});

describe("what waits for a person", () => {
  it("counts new items and the requests sent to them, and nothing for an auditor", () => {
    expect(countWaiting(start(), maya, now)).toBe(5);
    expect(countWaiting(start(), jordan, now)).toBe(6);
    expect(countWaiting(start(), priya, now)).toBe(0);
  });

  it("goes down once something is decided", () => {
    const after = change({ type: "stop", ids: ["finance-faq-bot"], reason: "Why" });
    expect(countWaiting(after, maya, now)).toBe(4);
  });
});

describe("servers", () => {
  const read = { name: "Read a document", data: "Internal" };

  it("adds one that no agent can use yet", () => {
    const after = change({ type: "add-server", id: "s1", draft: documents, tools: [read] });
    expect(item(after, "s1")).toMatchObject({ status: "active", owner: "Lena Ortiz" });
    expect(item(after, "s1").history[0]?.what).toBe("MCP server connected, with 1 tool");
  });

  it.each([
    ["http://documents.example/mcp", "Docs", "The address must start with https://."],
    [
      "https://documents.example/mcp",
      "case SYSTEM",
      "An MCP server called Case system already exists.",
    ],
    ["https://cases.northwind.example/mcp", "Docs", "Case system already uses this address."],
  ])("refuses %s as %s", (url, name, message) => {
    expect(() =>
      change({ type: "add-server", id: "s1", draft: { ...documents, url, name }, tools: [read] }),
    ).toThrow(message);
  });

  it("needs the kind of data for each tool", () => {
    expect(() =>
      change({
        type: "add-server",
        id: "s1",
        draft: documents,
        tools: [{ name: "Read", data: "" }],
      }),
    ).toThrow("Say what kind of data each tool touches.");
  });

  it("takes a removed tool away from the agents that had it, blocked ones too", () => {
    const before = start();
    const withBlocked = {
      ...before,
      items: before.items.map((one) =>
        one.id === "rent-estimator" ? { ...one, grants: ["case-system:Update a case"] } : one,
      ),
    };
    const server = item(before, "case-system");
    const connection = server.connection;
    if (!connection) throw new Error("no connection");
    const after = change(
      {
        type: "edit-server",
        id: "case-system",
        draft: { ...connection, name: server.name, owner: server.owner ?? "" },
        tools: connection.tools.filter((tool) => tool.name !== "Update a case"),
        keyReplaced: false,
      },
      maya,
      withBlocked,
    );
    expect(item(after, "intake-agent").grants).toEqual([
      "models:Model Y",
      "case-system:Search cases",
    ]);
    expect(item(after, "intake-agent").history[0]).toMatchObject({
      what: "Access changed: removed Update a case",
      why: "Taken off Case system.",
    });
    expect(item(after, "rent-estimator").grants).toEqual([]);
    expect(item(after, "case-system").history[0]?.what).toBe("Connection changed: tools");
  });
});
