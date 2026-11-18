import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { getApprovalsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { ApprovalSummary } from "../services/approval-types";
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

describe("ApprovalTable", () => {
  it("shows who asked, for whom, what, under which rule, and when it expires", () => {
    const row = approval({
      status: "pending",
      actor: { id: "a1", type: "agent", displayName: "Intake assistant" },
      onBehalfOf: { id: "p1", type: "person", displayName: "Sam Ortiz" },
      action: "export",
      resource: { id: "r1", type: "data_source", displayName: "Tenant arrears" },
      rule: { id: "u1", key: "finance-export-approval", description: "Exports need a lead" },
    });
    render(<ApprovalTable approvals={[row]} status="pending" {...paging} />);

    expect(screen.getByText("Intake assistant")).toBeInTheDocument();
    expect(screen.getByText("for Sam Ortiz", { exact: false })).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Asked to" })).toBeInTheDocument();
    expect(screen.getByText("Export Tenant arrears")).toBeInTheDocument();
    expect(screen.getByText("finance-export-approval")).toBeInTheDocument();
    expect(screen.getByText("Exports need a lead")).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Expires" })).toBeInTheDocument();
  });

  it("names who decided an approved one", () => {
    const row = approval({
      status: "approved",
      decidedAt: "2026-11-12T09:30:00Z",
      decidedBy: { id: "p2", type: "person", displayName: "Maya Chen" },
    });
    render(<ApprovalTable approvals={[row]} status="approved" {...paging} />);

    expect(screen.getByRole("columnheader", { name: "Decided" })).toBeInTheDocument();
    expect(screen.getByText("by Maya Chen", { exact: false })).toBeInTheDocument();
  });

  it("shows when an expired one expired", () => {
    render(
      <ApprovalTable approvals={[approval({ status: "expired" })]} status="expired" {...paging} />,
    );

    expect(screen.getByRole("columnheader", { name: "Expired" })).toBeInTheDocument();
  });

  it("has Approve and Deny only when given onDecide, and says which row", async () => {
    const row = approval({ id: "ap-1", status: "pending" });
    const { rerender } = render(<ApprovalTable approvals={[row]} status="pending" {...paging} />);
    expect(screen.queryByRole("columnheader", { name: "Actions" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();

    const onDecide = vi.fn();
    rerender(<ApprovalTable approvals={[row]} status="pending" onDecide={onDecide} {...paging} />);
    await userEvent.click(screen.getByRole("button", { name: "Deny" }));

    expect(screen.getByRole("columnheader", { name: "Actions" })).toBeInTheDocument();
    expect(onDecide).toHaveBeenCalledWith(row, "deny");
  });
});
