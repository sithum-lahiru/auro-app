import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getDecisionsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { DecisionSummary } from "../services/overview-types";
import { RecentDecisions } from "./RecentDecisions";

function decision(overrides: Partial<DecisionSummary>): DecisionSummary {
  const [base] = getDecisionsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, ...overrides };
}

describe("RecentDecisions' Time", () => {
  // 16:00 on 30 Nov. Only Date is faked, so React Aria's own timers run as usual.
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date(2026, 10, 30, 16, 0), toFake: ["Date"] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("reads today's decisions by the time alone, on a 24-hour clock, with the date in the title", () => {
    const today = new Date(2026, 10, 30, 9, 26).toISOString();
    const decisions = [
      decision({ id: "d1", at: new Date(2026, 10, 30, 14, 2).toISOString() }),
      decision({ id: "d2", at: today }),
      decision({ id: "d3", at: new Date(2026, 10, 28, 14, 2).toISOString() }),
    ];
    render(<RecentDecisions decisions={decisions} />);

    expect(screen.getByText("14:02")).toBeInTheDocument();
    const time = screen.getByText("09:26");
    expect(time.tagName).toBe("TIME");
    expect(time).toHaveAttribute("datetime", today);
    expect(time).toHaveAttribute("title", "30 Nov, 09:26");
    expect(time).toHaveClass("font-mono");
    expect(screen.getByText("28 Nov, 14:02")).toHaveClass("font-mono");
  });
});
