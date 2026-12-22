import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import {
  getApprovalsListResponseMock,
  getDecisionsGetResponseMock,
  getGetSummaryResponseMock,
} from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

let roles = ["admin"];
const requested: string[] = [];
const nine = "00000000-0000-4000-8000-000000000009";
const ten = "00000000-0000-4000-8000-000000000010";

/** A pending approval, asked by `displayName`. */
function pending(id: string, displayName: string) {
  return getApprovalsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({
      ...item,
      id,
      status: "pending" as const,
      actor: { id, type: "agent" as const, displayName },
      onBehalfOf: undefined,
      action: "export" as const,
      resource: { id: "r1", type: "data_source" as const, displayName: "Tenant arrears" },
      // In the viewer's pool, an hour before it expires, so the panel offers the buttons.
      expiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
      canDecide: true,
    }));
}
// Newest first, as the contract lists them. An approve takes its row out.
let waiting = [...pending(ten, "Second agent"), ...pending(nine, "First agent")];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Megan Carter", roles })),
  http.get("*/api/v1/deployment", () =>
    HttpResponse.json({ organisationName: "Northwind Housing Agency" }),
  ),
  http.get("*/api/v1/summary", () => HttpResponse.json(getGetSummaryResponseMock())),
  http.get("*/api/v1/approvals", () => HttpResponse.json({ items: waiting })),
  http.post("*/api/v1/approvals/:id/approve", ({ params }) => {
    waiting = waiting.filter((row) => row.id !== params.id);
    return HttpResponse.json({ id: params.id, status: "approved" });
  }),
  http.get("*/api/v1/decisions/:id", () => HttpResponse.json(getDecisionsGetResponseMock())),
  http.get("*/api/v1/decisions", () => HttpResponse.json({ items: [] })),
  http.get("*/api/v1/policies", () => HttpResponse.json({ items: [] })),
  http.get("*/api/v1/evidence-packs", () => HttpResponse.json({ items: [] })),
);
// Every request, handled or not. An unhandled one only fails its fetch, not
// the test, so the approver's test reads this list instead.
server.events.on("request:start", ({ request }) => {
  requested.push(new URL(request.url).pathname);
});
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  roles = ["admin"];
  requested.length = 0;
  waiting = [...pending(ten, "Second agent"), ...pending(nine, "First agent")];
});
afterAll(() => server.close());

function renderAt(url: string) {
  const queryClient = createQueryClient();
  const history = createMemoryHistory({ initialEntries: [url] });
  const router = createRouter({ routeTree, history, context: { queryClient } });
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router, history };
}

const banner = () =>
  screen.findByRole("region", { name: "Waiting for a decision" }, { timeout: 5000 });
const asked = (read: string) => requested.filter((path) => path.endsWith(`/api/v1/${read}`)).length;

describe("/overview", () => {
  it("shows an admin the title and a skeleton, and asks for no lists", async () => {
    renderAt("/overview");

    // The first wait in the file also covers loading the route tree, which can
    // outlast the default second on a slow runner.
    expect(
      await screen.findByRole("heading", { level: 1, name: "Overview" }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(screen.getByText(/This page isn't ready yet/)).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Waiting for a decision" }),
    ).not.toBeInTheDocument();
    // Let any request a Section would make go out before checking there was none.
    await act(() => new Promise((resolve) => setTimeout(resolve, 200)));
    expect(["decisions", "approvals", "policies", "evidence-packs"].map(asked)).toEqual([
      0, 0, 0, 0,
    ]);
  });

  it("shows an approver one denied state, and asks for nothing the Overview reads", async () => {
    roles = ["approver"];
    renderAt("/overview");

    expect(
      await screen.findByText(
        "The Overview needs the admin or auditor role.",
        {},
        { timeout: 5000 },
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 1, name: "Overview" })).not.toBeInTheDocument();
    // Let any request a Section would make go out before checking there was none.
    await act(() => new Promise((resolve) => setTimeout(resolve, 200)));
    const overviewReads = ["summary", "decisions", "approvals", "policies", "evidence-packs"];
    expect(
      requested.filter((path) => overviewReads.some((read) => path.endsWith(`/api/v1/${read}`))),
    ).toEqual([]);
  });

  // Skipped while the page is a stand-in (OverviewSkeleton), as its banner opens the panel.
  it.skip("opens the banner's approval beside the Overview, in a new history entry", async () => {
    const { router, history } = renderAt("/overview");

    await userEvent.click(within(await banner()).getByRole("button", { name: "Review" }));

    expect(
      await screen.findByRole("region", { name: "Export Tenant arrears" }),
    ).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ approval: nine });
    expect(history.length).toBe(2);
  });

  // Skipped while the page is a stand-in (OverviewSkeleton), as its banner opens the panel.
  it.skip("closes the panel after a decision by replacing the entry, and moves focus", async () => {
    const user = userEvent.setup();
    const { router, history } = renderAt("/overview");

    await user.click(within(await banner()).getByRole("button", { name: "Review" }));
    const panel = await screen.findByRole("region", { name: "Export Tenant arrears" });
    const before = { summary: asked("summary"), approvals: asked("approvals") };
    await user.click(within(panel).getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(history.length).toBe(2);
    expect(asked("summary")).toBeGreaterThan(before.summary);
    expect(asked("approvals")).toBeGreaterThan(before.approvals);
    expect(await banner()).toHaveTextContent("Second agent wants to export Tenant arrears");
    await waitFor(() => expect(screen.getByRole("button", { name: "Review" })).toHaveFocus());

    // The last one leaves no banner, so focus goes to the page's heading.
    await user.click(screen.getByRole("button", { name: "Review" }));
    const last = await screen.findByRole("region", { name: "Export Tenant arrears" });
    await user.click(within(last).getByRole("button", { name: "Approve" }));
    await waitFor(() =>
      expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toHaveFocus(),
    );
    expect(
      screen.queryByRole("region", { name: "Waiting for a decision" }),
    ).not.toBeInTheDocument();
  });

  // Skipped while the page is a stand-in (OverviewSkeleton), as its banner opens the panel.
  it.skip("keeps the panel and the refusal when a 409 takes the row out of the list", async () => {
    const user = userEvent.setup();
    const title = "This approval was already decided.";
    server.use(
      http.post("*/api/v1/approvals/:id/approve", ({ params }) => {
        waiting = waiting.filter((row) => row.id !== params.id);
        return HttpResponse.json({ type: "conflict", status: 409, title }, { status: 409 });
      }),
    );
    renderAt("/overview");

    await user.click(within(await banner()).getByRole("button", { name: "Review" }));
    const panel = await screen.findByRole("region", { name: "Export Tenant arrears" });
    const before = asked("approvals");
    await user.click(within(panel).getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(asked("approvals")).toBeGreaterThan(before));
    expect(await within(panel).findByText(title)).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByRole("region", { name: "Waiting for a decision" })).toHaveTextContent(
        "Second agent wants to export Tenant arrears",
      ),
    );
    expect(screen.queryByText(/isn't waiting for a decision/)).not.toBeInTheDocument();
  });

  // Skipped while the page is a stand-in (OverviewSkeleton), as its banner opens the panel.
  it.skip("opens a shared link's approval in the panel", async () => {
    renderAt(`/overview?approval=${nine}`);

    expect(
      await screen.findByRole("region", { name: "Export Tenant arrears" }, { timeout: 5000 }),
    ).toBeInTheDocument();
  });

  it("drops an approval id that isn't a UUID, with replace", async () => {
    const { router, history } = renderAt("/overview?approval=not-a-uuid");

    expect(
      await screen.findByRole("heading", { level: 1, name: "Overview" }, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
  });

  it("shows how many are waiting in the menu", async () => {
    server.use(
      http.get("*/api/v1/summary", () =>
        HttpResponse.json(getGetSummaryResponseMock({ approvalsWaiting: 7 })),
      ),
    );
    renderAt("/overview");
    expect(await screen.findByRole("link", { name: "Access Control, 7 waiting" })).toBeVisible();
  });
});
