import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { getGetMeQueryKey, getGetSummaryQueryKey } from "../../../shared/api/client";
import {
  getGetMeMockHandler,
  getGetSummaryMockHandler,
  getGetSummaryResponseMock,
} from "../../../shared/api/mocks/index.msw";
import type { Role } from "../../../shared/api/model";
import { createQueryClient } from "../../../shared/services/query-client";
import { ScreenNavSection } from "./ScreenNavSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

// Every request to /summary, so a test can say there was none.
let summaryRequests = 0;
function summary(approvalsWaiting: number) {
  return getGetSummaryMockHandler(() => {
    summaryRequests += 1;
    return getGetSummaryResponseMock({ approvalsWaiting });
  });
}

function summaryProblem(status: number) {
  return http.get("*/api/v1/summary", () => {
    summaryRequests += 1;
    return HttpResponse.json({ type: "x", status, title: "Not for you." }, { status });
  });
}

function renderSection(roles: Role[], waiting = summary(0)) {
  summaryRequests = 0;
  server.use(getGetMeMockHandler({ displayName: "Jordan Blake", roles }), waiting);
  const client = createQueryClient();
  // The console retries a 5xx with backoff; these tests want only the final state.
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <ScreenNavSection currentPath="/decisions" />
    </QueryClientProvider>,
  );
  return client;
}

async function liveLinksFor(roles: Role[]) {
  renderSection(roles);
  const nav = await screen.findByRole("navigation", { name: "Primary" });
  return within(nav)
    .getAllByRole("link")
    .filter((link) => link.hasAttribute("href"))
    .map((link) => link.textContent);
}

describe("ScreenNavSection", () => {
  it.each<Role>(["admin", "auditor"])("links all nine screens for %s", async (role) => {
    expect(await liveLinksFor([role])).toEqual([
      "Overview",
      "Approvals",
      "Access control",
      "Audit trail",
      "Policies",
      "Rules",
      "Agents and MCP",
      "Microsoft",
      "Evidence",
    ]);
  });

  it("shows an approver only Platform's Approvals and Access control, with no count and no summary request", async () => {
    const client = renderSection(["approver"], summary(3));
    const nav = await screen.findByRole("navigation", { name: "Primary" });

    expect(within(nav).queryByRole("heading")).not.toBeInTheDocument();
    const lists = within(nav).getAllByRole("list");
    expect(lists).toHaveLength(1);
    expect(lists[0]).toHaveAccessibleName("Platform");
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["Approvals", "Access control"]);
    expect(client.getQueryState(getGetSummaryQueryKey())?.fetchStatus).toBe("idle");
    expect(summaryRequests).toBe(0);
  });

  it("renders no navigation for a person with no role", async () => {
    const client = renderSection([]);

    await waitFor(() => expect(client.getQueryState(getGetMeQueryKey())?.status).toBe("success"));
    expect(screen.queryByRole("navigation", { name: "Primary" })).not.toBeInTheDocument();
  });
});

describe("ScreenNavSection: the waiting count", () => {
  it("shows an auditor the count, spoken as part of Approvals' name", async () => {
    renderSection(["auditor"], summary(3));

    const approvals = await screen.findByRole("link", { name: "Approvals, 3 waiting" });
    expect(within(approvals).getByText("3")).toBeInTheDocument();
  });

  it.each([
    ["a 403", summaryProblem(403)],
    ["a 500", summaryProblem(500)],
    ["0 waiting", summary(0)],
  ])("shows no count and no error on %s", async (_, waiting) => {
    const client = renderSection(["admin"], waiting);

    await waitFor(() =>
      expect(client.getQueryState(getGetSummaryQueryKey())?.status).toMatch(/success|error/),
    );
    expect(summaryRequests).toBe(1);
    expect(screen.getByRole("link", { name: "Approvals" })).toHaveTextContent(/^Approvals$/);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("keeps the last count when a refresh of the summary fails", async () => {
    const client = renderSection(["admin"], summary(3));
    await screen.findByRole("link", { name: "Approvals, 3 waiting" });

    server.use(summaryProblem(500));
    await client.invalidateQueries({ queryKey: getGetSummaryQueryKey() });

    await waitFor(() =>
      expect(client.getQueryState(getGetSummaryQueryKey())?.status).toBe("error"),
    );
    expect(screen.getByRole("link", { name: "Approvals, 3 waiting" })).toBeInTheDocument();
  });

  it("shows the new count once the summary is invalidated, as after a decision", async () => {
    let waiting = 3;
    const client = renderSection(
      ["admin"],
      getGetSummaryMockHandler(() => getGetSummaryResponseMock({ approvalsWaiting: waiting })),
    );
    await screen.findByRole("link", { name: "Approvals, 3 waiting" });

    waiting = 2;
    await client.invalidateQueries({ queryKey: getGetSummaryQueryKey() });

    expect(await screen.findByRole("link", { name: "Approvals, 2 waiting" })).toBeInTheDocument();
  });
});

describe("ScreenNavSection: refresh", () => {
  // "a decision made elsewhere": the sidebar's half. The list's is in ApprovalTabsSection.
  it("drops the count within 10 seconds of the last approval being decided elsewhere", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let waiting = 1;
    renderSection(
      ["admin"],
      getGetSummaryMockHandler(() => getGetSummaryResponseMock({ approvalsWaiting: waiting })),
    );
    await screen.findByRole("link", { name: "Approvals, 1 waiting" });

    waiting = 0;
    await act(() => vi.advanceTimersByTimeAsync(10_000));

    expect(await screen.findByRole("link", { name: "Approvals" })).toHaveTextContent(/^Approvals$/);
    vi.useRealTimers();
  });
});
