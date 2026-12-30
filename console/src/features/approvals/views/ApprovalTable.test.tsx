import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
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
      onBehalfOf: { id: "p1", type: "person", displayName: "Megan Carter" },
      action: "call",
      resource: { id: "r1", type: "tool", displayName: "Update a case" },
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
    expect(body).toHaveTextContent("Applicant helper for Megan Carter");
    // The person acted for is a line of its own, as in the mockup.
    expect(within(body).getByText("for Megan Carter")).toBeInTheDocument();
    // An agent has the mockup's mark before its name, hidden from screen readers.
    expect(body.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
    expect(within(body).getByText("Update a case")).toBeInTheDocument();
    expect(within(body).getByText("Needs approval")).toBeInTheDocument();
    // A length isn't a point in time, so Waiting is no <time> (AURO-191).
    const waiting = within(body).getByText("9 min");
    expect(waiting.tagName).toBe("SPAN");
    expect(body.querySelector("time")).toBeNull();
  });

  it.each([["agent"], ["vendor_agent"]] as const)("gives an %s the agent mark", (type) => {
    const row = approval({ actor: { id: "a1", type, displayName: "Applicant helper" } });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    const [, body] = screen.getAllByRole("row");
    expect(body?.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
  });

  // The mark means an agent, so a person or an app that asked gets none.
  it.each([["person"], ["app"]] as const)("gives a %s that asked no agent mark", (type) => {
    const row = approval({ actor: { id: "p1", type, displayName: "Sam Osborne" } });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    const [, body] = screen.getAllByRole("row");
    expect(body?.querySelector("svg")).toBeNull();
  });

  it("words a write with the word between, and a call to an unnamed tool by its id", () => {
    const rows = [
      approval({
        id: "ap-1",
        action: "write",
        resource: { id: "r2", type: "system", displayName: "Case system" },
      }),
      approval({ id: "ap-2", action: "call", resource: { id: "r9", type: "tool" } }),
    ];
    render(<ApprovalTable approvals={rows} {...paging} />);

    expect(screen.getByText("Write to Case system")).toBeInTheDocument();
    expect(screen.getByText("Call r9")).toBeInTheDocument();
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

describe("ApprovalTable's Waiting", () => {
  // A local time, in the suite's own zone, as a viewer sees it.
  const local = (d: number, h: number, m: number) => new Date(2026, 10, d, h, m).toISOString();
  const asked = local(24, 10, 39);

  // Noon on 30 Nov, six days after the closed rows were asked. Only Date is
  // faked, so React Aria's own timers run as usual.
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date(2026, 10, 30, 12, 0), toFake: ["Date"] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("counts a pending row to now", () => {
    const row = approval({ status: "pending", requestedAt: local(30, 11, 51) });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    expect(screen.getByText("9 min")).toHaveAttribute("title", "Asked 30 Nov, 2026 - 11:51AM");
  });

  // "Waiting".
  it("writes a pending row's and a closed row's Waiting in a span with its title, and no time element", () => {
    const pending = approval({
      id: "ap-pending",
      status: "pending",
      requestedAt: local(30, 11, 51),
    });
    const approved = approval({
      id: "ap-approved",
      status: "approved",
      requestedAt: asked,
      decidedAt: local(24, 10, 41),
    });
    render(<ApprovalTable approvals={[pending, approved]} {...paging} />);

    const nine = screen.getByText("9 min");
    const two = screen.getByText("2 min");
    expect(nine.tagName).toBe("SPAN");
    expect(nine).toHaveAttribute("title", "Asked 30 Nov, 2026 - 11:51AM");
    expect(two.tagName).toBe("SPAN");
    expect(two).toHaveAttribute(
      "title",
      "Asked 24 Nov, 2026 - 10:39AM · decided 24 Nov, 2026 - 10:41AM",
    );
    expect(screen.getByRole("grid").querySelector("time")).toBeNull();
  });

  it.each(["approved", "denied"] as const)(
    "counts an %s row to its decision, not to now",
    (status) => {
      const row = approval({ status, requestedAt: asked, decidedAt: local(24, 10, 41) });
      render(<ApprovalTable approvals={[row]} {...paging} />);

      expect(screen.getByText("2 min")).toHaveAttribute(
        "title",
        "Asked 24 Nov, 2026 - 10:39AM · decided 24 Nov, 2026 - 10:41AM",
      );
    },
  );

  it("counts an expired row to its expiry, which has no decidedAt", () => {
    const row = approval({ status: "expired", requestedAt: asked, expiresAt: local(25, 10, 39) });
    render(<ApprovalTable approvals={[row]} {...paging} />);

    expect(screen.getByText("1 day")).toHaveAttribute(
      "title",
      "Asked 24 Nov, 2026 - 10:39AM · expired 25 Nov, 2026 - 10:39AM",
    );
  });

  // Nothing sets cancelled today, and a decided row should always have its decidedAt.
  it.each(["cancelled", "approved"] as const)("reads — for a %s row with no end", (status) => {
    render(<ApprovalTable approvals={[approval({ status, requestedAt: asked })]} {...paging} />);

    expect(screen.getByText("—")).toHaveAttribute("title", "Asked 24 Nov, 2026 - 10:39AM");
  });
});
