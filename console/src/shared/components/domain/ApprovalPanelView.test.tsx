import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { getApprovalsListResponseMock } from "../../api/mocks/index.msw";
import type { ApprovalSummary } from "../../services/approval-types";
import { ApprovalPanelView } from "./ApprovalPanelView";

const minute = 60_000;
const hour = 60 * minute;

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
    approverGroup: undefined,
    ...overrides,
  };
}

/** Each line of the decision chain, in order. */
function chain() {
  return within(screen.getByRole("list", { name: "Decision chain" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);
}

/** Each label in the panel's list, with the value beside it. */
function listed() {
  return Object.fromEntries(
    screen
      .getAllByRole("term")
      .map((term) => [term.textContent, term.nextElementSibling?.textContent]),
  );
}

describe("ApprovalPanelView", () => {
  it("shows scene 4's status, expiry, person, action with its tool, and rule", () => {
    // Scene 4's approval, which expires a little over 23 hours from now.
    const scene4 = approval({
      status: "pending",
      expiresAt: new Date(Date.now() + 23 * hour + 5 * minute).toISOString(),
      actor: { id: "a1", type: "agent", displayName: "Applicant helper" },
      onBehalfOf: { id: "p1", type: "person", displayName: "Megan Carter" },
      action: "call",
      resource: { id: "r1", type: "tool", displayName: "Update a case" },
      rule: { id: "u1", key: "case-updates-need-approval" },
      approverGroup: { id: "g1", key: "finance-leads", displayName: "Finance leads" },
    });
    render(<ApprovalPanelView approval={scene4} />);

    expect(screen.getByText("Needs approval")).toBeInTheDocument();
    expect(screen.getByText("Expires in 23 hours")).toBeInTheDocument();
    // The mockup's second line, as Auro has it: a retry after expiry opens a new approval.
    expect(screen.getByText(/the next try opens a new approval/)).toBeInTheDocument();
    // A call's tool goes in Action, and there's no Resource row.
    expect(listed()).toEqual({
      "Acting for": "Megan Carter",
      Action: "Call · Update a case",
      Approver: "Finance leads",
    });
    expect(chain()).toEqual(["Rule case-updates-need-approval requires a person"]);
  });

  it("keeps Action and Resource apart for anything but a call", () => {
    const write = approval({
      status: "pending",
      action: "write",
      resource: { id: "r2", type: "system", displayName: "Case system" },
    });
    render(<ApprovalPanelView approval={write} />);

    expect(listed()).toEqual({ Action: "Write", Resource: "Case system" });
  });

  it("says who decided an approved one, and when, with no expiry", () => {
    render(
      <ApprovalPanelView
        approval={approval({
          status: "approved",
          action: "call",
          decidedAt: "2026-11-26T09:30:00Z",
          decidedBy: { id: "p2", type: "person", displayName: "Jordan Blake" },
        })}
      />,
    );

    expect(screen.getByText("Approved")).toBeInTheDocument();
    expect(listed().Decided).toMatch(/ by Jordan Blake$/);
    expect(screen.queryByText(/^Expires in/)).not.toBeInTheDocument();
  });

  it("puts the identity check first in the decision chain, only when it's given", () => {
    const pending = approval({
      status: "pending",
      action: "call",
      rule: { id: "u1", key: "case-updates-need-approval" },
    });
    const { rerender } = render(<ApprovalPanelView approval={pending} identification="signed" />);
    expect(chain()).toEqual([
      "Identity verified · signed token",
      "Rule case-updates-need-approval requires a person",
    ]);

    rerender(<ApprovalPanelView approval={pending} />);
    expect(chain()).toEqual(["Rule case-updates-need-approval requires a person"]);
  });

  // The tick means verified, so only a signed identity gets it.
  it.each([
    ["signed", "verified"],
    ["asserted", "unverified"],
    ["observed", "unverified"],
  ] as const)("marks a %s identity as %s", (identification, mark) => {
    render(
      <ApprovalPanelView
        approval={approval({ status: "pending", action: "call" })}
        identification={identification}
      />,
    );

    const [line] = within(screen.getByRole("list", { name: "Decision chain" })).getAllByRole(
      "listitem",
    );
    expect(line?.querySelector("[data-mark]")).toHaveAttribute("data-mark", mark);
  });

  it("shows no decision chain with neither an identity check nor a rule", () => {
    render(<ApprovalPanelView approval={approval({ status: "pending", action: "call" })} />);

    expect(screen.queryByRole("list", { name: "Decision chain" })).not.toBeInTheDocument();
  });

  it("says when an expired one expired, and names no one", () => {
    render(<ApprovalPanelView approval={approval({ status: "expired", action: "call" })} />);

    expect(listed().Expired).toBeDefined();
    expect(listed().Decided).toBeUndefined();
  });

  it("puts the Approver after Action and Resource, before how it closed", () => {
    render(
      <ApprovalPanelView
        approval={approval({
          status: "approved",
          action: "write",
          resource: { id: "r2", type: "system", displayName: "Case system" },
          approverGroup: { id: "g1", key: "finance-leads", displayName: "Finance leads" },
          decidedAt: "2026-11-26T09:30:00Z",
        })}
      />,
    );

    expect(Object.keys(listed())).toEqual(["Action", "Resource", "Approver", "Decided"]);
  });

  // "a group with no display name".
  it("names a group with no display name by its key", () => {
    render(
      <ApprovalPanelView
        approval={approval({
          status: "pending",
          action: "call",
          approverGroup: { id: "g1", key: "finance-leads" },
        })}
      />,
    );

    expect(listed().Approver).toBe("finance-leads");
  });

  // "an approval from before the group was kept".
  it("has no Approver row with no approver group", () => {
    render(<ApprovalPanelView approval={approval({ status: "pending", action: "call" })} />);

    expect(listed().Approver).toBeUndefined();
  });

  // "past its expiry, still pending", in the View.
  it("says a pending one past its expiry has expired, and nobody can decide it", () => {
    const now = Date.parse("2026-11-25T14:01:00Z");
    render(
      <ApprovalPanelView
        approval={approval({
          status: "pending",
          action: "call",
          expiresAt: "2026-11-25T14:00:00Z",
        })}
        now={now}
      />,
    );

    expect(screen.getByText("Needs approval")).toBeInTheDocument();
    expect(screen.getByText("Expired")).toBeInTheDocument();
    expect(screen.getByText(/Nobody can decide it now\./)).toBeInTheDocument();
    expect(screen.queryByText(/^Expires in|^Past its expiry/)).not.toBeInTheDocument();
  });
});
