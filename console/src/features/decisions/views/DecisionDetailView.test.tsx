import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { getDecisionsGetResponseMock } from "../../../shared/api/mocks/index.msw";
import { DecisionDetailView } from "./DecisionDetailView";

describe("DecisionDetailView", () => {
  it("shows a pending decision's approval and when it expires", () => {
    const decision = getDecisionsGetResponseMock({
      kind: "decision",
      result: "pending",
      hash: "9f2c4e",
      history: [],
      approval: {
        id: "ap1",
        status: "pending",
        requestedAt: "2026-11-10T09:00:00Z",
        expiresAt: "2026-11-10T10:00:00Z",
        actor: { id: "a1", type: "agent" },
        action: "invoke",
      },
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Sent for approval")).toBeInTheDocument();
    expect(screen.getByText("Waiting for an approver")).toBeInTheDocument();
    expect(screen.getByText("Expires")).toBeInTheDocument();
    expect(screen.getByText("9f2c4e")).toBeInTheDocument();
  });

  it("shows who decided an approval and when, instead of its expiry", () => {
    const decision = getDecisionsGetResponseMock({
      kind: "decision",
      result: "pending",
      history: [],
      approval: {
        id: "ap1",
        status: "approved",
        requestedAt: "2026-11-10T09:00:00Z",
        expiresAt: "2026-11-10T10:00:00Z",
        decidedAt: "2026-11-10T09:05:00Z",
        decidedBy: { id: "p2", type: "person", displayName: "Jordan Blake" },
        actor: { id: "a1", type: "agent" },
        action: "invoke",
      },
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Approved")).toBeInTheDocument();
    expect(screen.getByText(/by Jordan Blake$/)).toBeInTheDocument();
    expect(screen.queryByText("Expires")).not.toBeInTheDocument();
  });

  it("says a blocked action was only tried", () => {
    const decision = getDecisionsGetResponseMock({
      kind: "decision",
      result: "deny",
      action: "export",
      resource: { id: "r1", type: "data_source", displayName: "Applicant files" },
      approval: undefined,
      history: [],
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Tried to export Applicant files")).toBeInTheDocument();
  });

  it("lists a corrected observation's earlier rows", () => {
    const [earlier] = getDecisionsGetResponseMock().history;
    if (!earlier) throw new Error("the mock has no history");
    const decision = getDecisionsGetResponseMock({
      kind: "observation",
      result: "allow",
      approval: undefined,
      history: [
        { ...earlier, kind: "observation", result: "deny", reason: "Labelled file, no label seen" },
      ],
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Earlier records")).toBeInTheDocument();
    expect(screen.getByText("Flagged")).toBeInTheDocument();
    expect(screen.getByText("Labelled file, no label seen")).toBeInTheDocument();
  });
});
