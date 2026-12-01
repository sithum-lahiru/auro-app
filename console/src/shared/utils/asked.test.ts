import { describe, expect, it } from "vitest";
import { getApprovalsListResponseMock } from "../api/mocks/index.msw";
import type { ApprovalSummary } from "../services/approval-types";
import { askedLabel, askedSentence } from "./asked";

function approval(overrides: Partial<ApprovalSummary>): ApprovalSummary {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    actor: { id: "a1", type: "agent", displayName: "Applicant helper" },
    resource: undefined,
    ...overrides,
  };
}

const updateACase = { id: "r1", type: "tool", displayName: "Update a case" } as const;
const caseSystem = { id: "r2", type: "system", displayName: "Case system" } as const;

describe("askedLabel", () => {
  it.each([
    ["a call to a named tool, as the tool's name", "call", updateACase, "Update a case"],
    ["a call to a tool with no name, by its id", "call", { id: "r9", type: "tool" }, "Call r9"],
    ["a write, with the word between", "write", caseSystem, "Write to Case system"],
    [
      "an export",
      "export",
      { id: "r3", type: "data_source", displayName: "Tenant arrears" },
      "Export Tenant arrears",
    ],
    [
      "a read",
      "read",
      { id: "r4", type: "data_source", displayName: "Applicant files" },
      "Read Applicant files",
    ],
    ["an invoke", "invoke", { id: "r5", type: "model", displayName: "Model X" }, "Invoke Model X"],
  ] as const)("reads %s", (_, action, resource, text) => {
    expect(askedLabel(approval({ action, resource }))).toBe(text);
  });

  it.each([
    ["call", "Call"],
    ["write", "Write"],
  ] as const)("reads a %s with no resource as the verb alone", (action, text) => {
    expect(askedLabel(approval({ action }))).toBe(text);
  });
});

describe("askedSentence", () => {
  it("names the actor, then the request with its first letter lowered", () => {
    expect(askedSentence(approval({ action: "call", resource: updateACase }))).toBe(
      "Applicant helper wants to update a case",
    );
    expect(askedSentence(approval({ action: "write", resource: caseSystem }))).toBe(
      "Applicant helper wants to write to Case system",
    );
  });

  it("keeps an acronym's case", () => {
    const sms = { id: "r6", type: "tool", displayName: "SMS the tenant" } as const;

    expect(askedSentence(approval({ action: "call", resource: sms }))).toBe(
      "Applicant helper wants to SMS the tenant",
    );
  });
});
