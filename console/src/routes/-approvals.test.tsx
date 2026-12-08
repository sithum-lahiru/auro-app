import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getApprovalsListResponseMock } from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

const requested: string[] = [];
const approvalId = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d";
// Set once the approval is approved, so the pending list no longer has it.
let approved = false;
const server = setupServer(
  http.get("*/api/v1/me", () =>
    HttpResponse.json({ displayName: "Priya Nair", roles: ["approver"] }),
  ),
  http.post("*/api/v1/approvals/:id/approve", () => {
    approved = true;
    return HttpResponse.json({ id: approvalId, status: "approved" });
  }),
  http.get("*/api/v1/approvals", ({ request }) => {
    requested.push(new URL(request.url).search);
    if (approved) return HttpResponse.json({ items: [] });
    const items = getApprovalsListResponseMock()
      .items.slice(0, 1)
      .map((item) => ({
        ...item,
        id: approvalId,
        status: "pending" as const,
        action: "call" as const,
        resource: { id: "r1", type: "tool" as const, displayName: "Update a case" },
        onBehalfOf: undefined,
        actor: { ...item.actor, displayName: "First actor" },
        // In Jordan's pool, an hour before it expires, so the panel offers the buttons.
        expiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
        canDecide: true,
      }));
    return HttpResponse.json({ items });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  requested.length = 0;
  approved = false;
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

describe("/approvals", () => {
  // "an old status link".
  it("drops an old status from the URL with replace, and opens on Waiting", async () => {
    const { router, history } = renderAt("/approvals?status=approved");

    // The first wait in the file also covers loading the route tree, which can
    // outlast the default second on a slow runner.
    expect(await screen.findByText("First actor", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByText("Risky actions wait here for a person.")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
    expect(screen.getByRole("tab", { name: /^Waiting/ })).toHaveAttribute("aria-selected", "true");
    expect(requested.every((search) => !search.includes("status"))).toBe(true);
  });

  // "a bad tab".
  it("drops a bad tab from the URL with replace, and opens on Waiting", async () => {
    const { router, history } = renderAt("/approvals?tab=maybe");

    expect(await screen.findByText("First actor")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
    expect(screen.getByRole("tab", { name: /^Waiting/ })).toHaveAttribute("aria-selected", "true");
  });

  it("opens the tab in the URL, and lists it under that tab", async () => {
    const { router } = renderAt("/approvals?tab=decided");

    expect(await screen.findByText("First actor")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ tab: "decided" });
    expect(screen.getByRole("tab", { name: "Decided" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tabpanel", { name: "Decided" })).toContainElement(
      screen.getByRole("grid", { name: "Approvals" }),
    );
  });

  // "a tab change closes the panel".
  it("closes the panel on a tab change, replacing the entry", async () => {
    const user = userEvent.setup();
    const { router, history } = renderAt(`/approvals?approval=${approvalId}`);
    await screen.findByRole("region", { name: "Update a case" });

    await user.click(screen.getByRole("tab", { name: "Decided" }));

    await waitFor(() => expect(router.state.location.search).toEqual({ tab: "decided" }));
    expect(history.length).toBe(1);
    expect(screen.queryByRole("region", { name: "Update a case" })).not.toBeInTheDocument();
  });

  // "Back closes the panel".
  it("opens a row's panel as a history entry, and Back closes it", async () => {
    const user = userEvent.setup();
    const { router, history } = renderAt("/approvals");

    await user.click(await screen.findByText("First actor"));

    expect(router.state.location.search).toEqual({ approval: approvalId });
    expect(history.length).toBe(2);
    expect(screen.getAllByRole("row")[1]).toHaveAttribute("aria-selected", "true");
    expect(await screen.findByRole("region", { name: "Update a case" })).toBeInTheDocument();
    // The open approval is view state, so the API never hears of it.
    expect(requested.every((search) => !search.includes("approval"))).toBe(true);

    history.back();

    await waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(screen.queryByRole("region", { name: "Update a case" })).not.toBeInTheDocument();
    expect(screen.getAllByRole("row")[1]).toHaveAttribute("aria-selected", "false");
  });

  it("closes the panel as a history entry, so Back reopens it", async () => {
    const user = userEvent.setup();
    const { router, history } = renderAt(`/approvals?approval=${approvalId}`);

    const panel = await screen.findByRole("region", { name: "Update a case" });
    await user.click(within(panel).getByRole("button", { name: "Close" }));

    await waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(history.length).toBe(2);

    history.back();

    expect(await screen.findByRole("region", { name: "Update a case" })).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ approval: approvalId });
  });

  it("keeps the tab when the panel closes on Decided", async () => {
    const user = userEvent.setup();
    const { router } = renderAt(`/approvals?tab=decided&approval=${approvalId}`);

    const panel = await screen.findByRole("region", { name: "Update a case" });
    await user.click(within(panel).getByRole("button", { name: "Close" }));

    await waitFor(() => expect(router.state.location.search).toEqual({ tab: "decided" }));
    expect(screen.getByRole("tab", { name: "Decided" })).toHaveAttribute("aria-selected", "true");
  });

  // "Back after a decision".
  it("closes the panel after a decision by replacing the entry, so Back opens no panel", async () => {
    const user = userEvent.setup();
    const { router, history } = renderAt("/approvals");

    await user.click(await screen.findByText("First actor"));
    const panel = await screen.findByRole("region", { name: "Update a case" });
    expect(history.length).toBe(2);
    await user.click(within(panel).getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(history.length).toBe(2);

    history.back();

    await waitFor(() => expect(router.state.location.pathname).toBe("/approvals"));
    expect(router.state.location.search).toEqual({});
    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(screen.queryByText(/isn't in this list/)).not.toBeInTheDocument();
  });

  it("drops an approval id that isn't a UUID, with replace", async () => {
    const { router, history } = renderAt("/approvals?approval=not-a-uuid");

    expect(await screen.findByText("First actor")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
  });
});
