import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import {
  getDecisionsListMockHandler,
  getDecisionsListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { RecentDecisionsSection } from "./RecentDecisionsSection";

let limits: (string | null)[] = [];
const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  limits = [];
});
afterAll(() => server.close());

function renderSection() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RecentDecisionsSection />
    </QueryClientProvider>,
  );
}

/** Mock decision n, a blocked export by its own agent, as a one-item list. */
const row = (n: number) =>
  getDecisionsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({
      ...item,
      id: `00000000-0000-4000-8000-00000000000${n}`,
      kind: "decision" as const,
      result: "deny" as const,
      action: "export" as const,
      actor: { id: `a${n}`, type: "agent" as const, displayName: `Intake assistant ${n}` },
      onBehalfOf: undefined,
      resource: { id: `r${n}`, type: "data_source" as const, displayName: "Applicant files" },
      rule: { id: `u${n}`, key: "pi.no-external-email" },
    }));

describe("RecentDecisionsSection", () => {
  it("lists the five newest with who, what, the result in text and the rule, with Audit trail not clickable", async () => {
    server.use(
      getDecisionsListMockHandler(({ request }) => {
        limits.push(new URL(request.url).searchParams.get("limit"));
        return { items: [1, 2, 3, 4, 5].flatMap(row), nextCursor: "c2" };
      }),
    );
    renderSection();

    const table = await screen.findByRole("grid", { name: "Recent decisions" });
    const rows = within(table).getAllByRole("row").slice(1);
    expect(rows).toHaveLength(5);
    expect(rows[0]).toHaveTextContent("Intake assistant 1");
    expect(rows[0]).toHaveTextContent("Tried to export Applicant files");
    expect(rows[0]).toHaveTextContent("Blocked");
    expect(rows[0]).toHaveTextContent("pi.no-external-email");
    // The time and the rule key stay on one line, as the mockup draws them (AURO-189).
    const [first] = rows;
    if (!first) throw new Error("the table has no rows");
    expect(within(first).getByRole("rowheader")).toHaveClass("whitespace-nowrap");
    expect(within(first).getByText("pi.no-external-email").closest("td")).toHaveClass(
      "whitespace-nowrap",
    );
    const auditTrail = screen.getByRole("link", { name: "Audit trail" });
    expect(auditTrail).toHaveAttribute("aria-disabled", "true");
    expect(auditTrail).not.toHaveAttribute("href");
    // One page of five, and no second page, though the list has more.
    expect(limits).toEqual(["5"]);
  });

  it("says there are none yet when the list is empty", async () => {
    server.use(getDecisionsListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No decisions yet.")).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Recent decisions" })).toBeInTheDocument();
  });
});

describe("RecentDecisionsSection: refresh", () => {
  afterEach(() => vi.useRealTimers());

  it("shows a new decision within 10 seconds, and keeps the list when a refresh fails", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let answer: "one" | "two" | "fail" = "one";
    server.use(
      http.get("*/api/v1/decisions", () => {
        limits.push(answer);
        if (answer === "fail") {
          return HttpResponse.json(
            { type: "internal", status: 500, title: "Down." },
            { status: 500 },
          );
        }
        return HttpResponse.json({ items: answer === "one" ? row(1) : [...row(2), ...row(1)] });
      }),
    );
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    render(
      <QueryClientProvider client={client}>
        <RecentDecisionsSection />
      </QueryClientProvider>,
    );
    await screen.findByText("Intake assistant 1");

    answer = "two";
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    expect(await screen.findByText("Intake assistant 2")).toBeInTheDocument();

    answer = "fail";
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    await waitFor(() => expect(limits).toContain("fail"));
    expect(screen.getByText("Intake assistant 2")).toBeInTheDocument();
    expect(screen.queryByText("Down.")).not.toBeInTheDocument();
  });
});
