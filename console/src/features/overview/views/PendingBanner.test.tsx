import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { getApprovalsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { PendingBanner } from "./PendingBanner";

const minute = 60_000;
const hour = 60 * minute;

/** The Applicant helper's call to `tool`, expiring a little over 23 hours from now. */
function call(tool: string, overrides: Partial<ApprovalSummary> = {}): ApprovalSummary {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    status: "pending",
    expiresAt: new Date(Date.now() + 23 * hour + 5 * minute).toISOString(),
    actor: { id: "a1", type: "agent", displayName: "Applicant helper" },
    onBehalfOf: undefined,
    action: "call",
    resource: { id: "r1", type: "tool", displayName: tool },
    ...overrides,
  };
}

/** The line under the title. */
const lineUnder = (title: string) => screen.getByText(title).nextElementSibling;

describe("PendingBanner", () => {
  it("names who asked in its title, and only who it's for and when it expires under it", () => {
    const scene4 = call("Update a case", {
      onBehalfOf: { id: "p1", type: "person", displayName: "Megan Carter" },
    });
    render(<PendingBanner approval={scene4} onReview={() => {}} />);

    expect(lineUnder("Applicant helper wants to update a case")).toHaveTextContent(
      /^Acting for Megan Carter\. Expires in 23 hours\.$/,
    );
  });

  it("keeps an acronym's case, and gives only the expiry when it acts for no one", () => {
    render(<PendingBanner approval={call("SMS the tenant")} onReview={() => {}} />);

    expect(lineUnder("Applicant helper wants to SMS the tenant")).toHaveTextContent(
      /^Expires in 23 hours\.$/,
    );
  });
});
