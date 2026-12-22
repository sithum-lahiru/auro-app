import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getDecisionsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { DecisionSummary } from "../services/decision-types";
import { DecisionTable } from "./DecisionTable";

function decision(overrides: Partial<DecisionSummary>): DecisionSummary {
  const [base] = getDecisionsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, onBehalfOf: undefined, ...overrides };
}

const noop = () => {};

describe("DecisionTable", () => {
  it("shows who acted for whom, the entry point and the result in words", () => {
    const row = decision({
      entryPoint: "gateway",
      kind: "decision",
      result: "deny",
      reason: "Personal information to an unapproved model",
      actor: { id: "a1", type: "agent", displayName: "Intake assistant" },
      onBehalfOf: { id: "p1", type: "person", displayName: "Sam Osborne" },
    });
    render(
      <DecisionTable
        decisions={[row]}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={noop}
      />,
    );

    expect(screen.getByText("Intake assistant")).toBeInTheDocument();
    expect(screen.getByText("for Sam Osborne", { exact: false })).toBeInTheDocument();
    expect(screen.getByText("Auro gateway")).toBeInTheDocument();
    expect(screen.getByText("Blocked")).toBeInTheDocument();
    expect(screen.getByText("Personal information to an unapproved model")).toBeInTheDocument();
  });

  // AURO-189: at 1280 with the panel open, the time wrapped and a reason ran to 11 lines.
  it("keeps Time on one line, and clamps the reason to two with its text still in the row", () => {
    const row = decision({ reason: "Case files stay inside Northwind Housing Agency." });
    render(
      <DecisionTable
        decisions={[row]}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={noop}
      />,
    );

    expect(screen.getByRole("columnheader", { name: "Time" })).toHaveClass("whitespace-nowrap");
    expect(screen.getByRole("rowheader")).toHaveClass("whitespace-nowrap");
    expect(screen.getByText("Case files stay inside Northwind Housing Agency.")).toHaveClass(
      "line-clamp-2",
    );
  });

  it("names its six columns in the mockup's order, with Rule kept", () => {
    render(
      <DecisionTable
        decisions={[decision({})]}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={noop}
      />,
    );

    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual([
      "Time",
      "Who",
      "Did what",
      "Entry point",
      "Rule",
      "Result",
    ]);
  });

  it("says a blocked action was only tried", () => {
    const row = decision({
      kind: "decision",
      result: "deny",
      action: "export",
      resource: { id: "r1", type: "data_source", displayName: "Applicant files" },
    });
    render(
      <DecisionTable
        decisions={[row]}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={noop}
      />,
    );

    expect(screen.getByText("Tried to export Applicant files")).toBeInTheDocument();
  });

  it("names every entry point without a vendor", () => {
    const rows = (["gateway", "hook", "connect"] as const).map((entryPoint, i) =>
      decision({ id: `d${i}`, entryPoint }),
    );
    render(
      <DecisionTable
        decisions={rows}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={noop}
      />,
    );

    expect(screen.getByText("Auro gateway")).toBeInTheDocument();
    expect(screen.getByText("Live hook")).toBeInTheDocument();
    expect(screen.getByText("Activity check")).toBeInTheDocument();
  });

  it("offers Load more only while there are more pages", async () => {
    const onLoadMore = vi.fn();
    const rows = [decision({})];
    const { rerender } = render(
      <DecisionTable
        decisions={rows}
        onOpen={noop}
        hasMore
        isLoadingMore={false}
        onLoadMore={onLoadMore}
      />,
    );
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(onLoadMore).toHaveBeenCalledOnce();

    rerender(
      <DecisionTable
        decisions={rows}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={onLoadMore}
      />,
    );
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("moves focus to the first new row after the last Load more", async () => {
    const first = decision({ id: "d1", reason: "First page row" });
    const second = decision({ id: "d2", reason: "Second page row" });
    const props = { onOpen: noop, isLoadingMore: false, onLoadMore: noop };
    const { rerender } = render(<DecisionTable {...props} decisions={[first]} hasMore />);

    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    rerender(<DecisionTable {...props} decisions={[first, second]} hasMore={false} />);

    const row = screen.getByText("Second page row").closest('[role="row"]');
    await waitFor(() => expect(row).toHaveFocus());
  });

  it("shows why Load more failed and keeps the button to retry", () => {
    render(
      <DecisionTable
        decisions={[decision({ id: "d1" })]}
        onOpen={noop}
        hasMore
        isLoadingMore={false}
        onLoadMore={noop}
        loadMoreError="Something went wrong on our side."
      />,
    );

    expect(screen.getByRole("alert")).toHaveTextContent("Something went wrong on our side.");
    expect(screen.getByRole("button", { name: "Load more" })).toBeInTheDocument();
  });
});

describe("DecisionTable's Time", () => {
  // 16:00 on 30 Nov. Only Date is faked, so React Aria's own timers run as usual.
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date(2026, 10, 30, 16, 0), toFake: ["Date"] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("reads today's rows by the time alone, in mono, with the date in the title", () => {
    const today = new Date(2026, 10, 30, 9, 26).toISOString();
    const rows = [
      decision({ id: "d1", at: today }),
      decision({ id: "d2", at: new Date(2026, 10, 28, 14, 2).toISOString() }),
    ];
    render(
      <DecisionTable
        decisions={rows}
        onOpen={noop}
        hasMore={false}
        isLoadingMore={false}
        onLoadMore={noop}
      />,
    );

    const time = screen.getByText("09:26");
    expect(time.tagName).toBe("TIME");
    expect(time).toHaveAttribute("datetime", today);
    expect(time).toHaveAttribute("title", "30 Nov, 09:26");
    expect(time).toHaveClass("font-mono");
    expect(screen.getByText("28 Nov, 14:02")).toHaveClass("font-mono");
  });
});
