import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getDecisionsListResponseMock } from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

// The redirect relies on the router merging validated params over raw ones, so
// this pins it in CI, where Playwright doesn't run.
const requested: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Maya Chen", roles: ["admin"] })),
  http.get("*/api/v1/decisions", ({ request }) => {
    requested.push(new URL(request.url).search);
    const items = getDecisionsListResponseMock()
      .items.slice(0, 1)
      .map((item) => ({ ...item, reason: "First row" }));
    return HttpResponse.json({ items });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  requested.length = 0;
});
afterAll(() => server.close());

describe("/decisions", () => {
  it("drops a bad value from the URL with replace, and never sends it to the API", async () => {
    const queryClient = createQueryClient();
    const history = createMemoryHistory({
      initialEntries: ["/decisions?result=maybe&entryPoint=hook"],
    });
    const router = createRouter({ routeTree, history, context: { queryClient } });
    render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    );

    // This first wait also covers loading the route tree, which can outlast the
    // default second on a slow runner, as in the /approvals route test.
    expect(await screen.findByText("First row", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ entryPoint: "hook" });
    expect(history.length).toBe(1);
    expect(requested.every((search) => !search.includes("result"))).toBe(true);
    expect(requested.some((search) => search.includes("entryPoint=hook"))).toBe(true);
  });
});
