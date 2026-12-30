import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { getDecisionsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { DecisionSummary } from "../services/overview-types";
import { RecentDecisions } from "./RecentDecisions";

function decision(overrides: Partial<DecisionSummary>): DecisionSummary {
  const [base] = getDecisionsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, ...overrides };
}

describe("RecentDecisions' Time", () => {
  it("reads each decision's date and time, in mono", () => {
    const today = new Date(2026, 10, 30, 9, 26).toISOString();
    const decisions = [
      decision({ id: "d2", at: today }),
      decision({ id: "d3", at: new Date(2026, 10, 28, 14, 2).toISOString() }),
    ];
    render(<RecentDecisions decisions={decisions} />);

    const time = screen.getByText("30 Nov, 2026 - 9:26AM");
    expect(time.tagName).toBe("TIME");
    expect(time).toHaveAttribute("datetime", today);
    expect(time).toHaveClass("font-mono");
    expect(screen.getByText("28 Nov, 2026 - 2:02PM")).toHaveClass("font-mono");
  });
});
