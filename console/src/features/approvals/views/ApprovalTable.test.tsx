import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { getApprovalsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { ApprovalTable } from "./ApprovalTable";

function approval(overrides: Partial<ApprovalSummary>): ApprovalSummary {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    onBehalfOf: undefined,
    resource: undefined,
    rule: undefined,
    decidedAt: undefined,
    decidedBy: undefined,
    ...overrides,
  };
}

const paging = { hasMore: false, isLoadingMore: false, onLoadMore: () => {} };
const minute = 60_000;

describe("ApprovalTable", () => {
  it("reads who, the request, the status and how long it has waited", () => {
    // Scene 4's approval, asked a little over nine minutes ago.
    const row = approval({
      status: "pending",
      requestedAt: new Date(Date.now() - 9 * minute - 5_000).toISOString(),
      actor: { id: "a1", type: "agent", displayName: "Applicant helper" },
      onBehalfOf: { id: "p1", type: "person", displayName: "Maya Chen" },
      action: "call",
      resource: { id: "r1", type: "tool", displayName: "update_case" },
    });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual([
      "Who",
      "Request",
      "Status",
      "Waiting",
    ]);
    const [, body] = screen.getAllByRole("row");
    if (!body) throw new Error("the table has no row");
    expect(body).toHaveTextContent("Applicant helper for Maya Chen");
    // The person acted for is a line of its own, as in the mockup.
    expect(within(body).getByText("for Maya Chen")).toBeInTheDocument();
    // An agent has the mockup's mark before its name, hidden from screen readers.
    expect(body.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
    expect(within(body).getByText("Call update_case")).toBeInTheDocument();
    expect(within(body).getByText("Needs approval")).toBeInTheDocument();
    expect(within(body).getByText("9 min")).toHaveAttribute("datetime", row.requestedAt);
  });

  it.each([["agent"], ["vendor_agent"]] as const)("gives an %s the agent mark", (type) => {
    const row = approval({ actor: { id: "a1", type, displayName: "Applicant helper" } });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    const [, body] = screen.getAllByRole("row");
    expect(body?.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
  });

  // The mark means an agent, so a person or an app that asked gets none.
  it.each([["person"], ["app"]] as const)("gives a %s that asked no agent mark", (type) => {
    const row = approval({ actor: { id: "p1", type, displayName: "Sam Ortiz" } });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    const [, body] = screen.getAllByRole("row");
    expect(body?.querySelector("svg")).toBeNull();
  });

  it.each([
    ["approved", "Approved"],
    ["denied", "Denied"],
    ["expired", "Expired"],
    ["cancelled", "Cancelled"],
  ] as const)("reads a %s approval as %s", (status, label) => {
    render(<ApprovalTable approvals={[approval({ status })]} {...paging} />);

    expect(screen.getByText(label)).toBeInTheDocument();
  });

  it("marks the open row, and opens another by its id", async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    const rows = [
      approval({ id: "ap-1", actor: { id: "a1", type: "agent", displayName: "Applicant helper" } }),
      approval({ id: "ap-2", actor: { id: "a2", type: "agent", displayName: "Intake assistant" } }),
    ];
    render(<ApprovalTable approvals={rows} selectedId="ap-1" onOpen={onOpen} {...paging} />);

    const [, open, other] = screen.getAllByRole("row");
    expect(open).toHaveAttribute("aria-selected", "true");
    expect(other).toHaveAttribute("aria-selected", "false");

    await user.click(screen.getByText("Intake assistant"));

    expect(onOpen).toHaveBeenCalledWith("ap-2");
  });

  it("has no Actions column: rows are decided in the panel", () => {
    render(<ApprovalTable approvals={[approval({ status: "pending" })]} {...paging} />);

    expect(screen.queryByRole("columnheader", { name: "Actions" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});
