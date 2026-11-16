import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getApprovalsListResponseMock } from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

const requested: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () =>
    HttpResponse.json({ displayName: "Priya Nair", roles: ["approver"] }),
  ),
  http.get("*/api/v1/approvals", ({ request }) => {
    requested.push(new URL(request.url).search);
    const items = getApprovalsListResponseMock()
      .items.slice(0, 1)
      .map((item) => ({
        ...item,
        onBehalfOf: undefined,
        actor: { ...item.actor, displayName: "First actor" },
      }));
    return HttpResponse.json({ items });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  requested.length = 0;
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
  it("drops a bad status from the URL with replace, and lists pending approvals", async () => {
    const { router, history } = renderAt("/approvals?status=maybe");

    // The first wait in the file also covers loading the route tree, which can
    // outlast the default second on a slow runner.
    expect(await screen.findByText("First actor", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
    expect(requested.every((search) => search.includes("status=pending"))).toBe(true);
  });

  it("keeps a known status and asks the API for it", async () => {
    const { router } = renderAt("/approvals?status=approved");

    expect(await screen.findByText("First actor")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ status: "approved" });
    expect(requested.every((search) => search.includes("status=approved"))).toBe(true);
  });
});
