import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { createQueryClient } from "../shared/services/query-client";

// The redirect relies on the router merging validated params over raw ones, so
// this pins it in CI, where Playwright doesn't run.
const requested: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () =>
    HttpResponse.json({ displayName: "Megan Carter", roles: ["admin"] }),
  ),
  http.get("*/api/v1/decisions", ({ request }) => {
    requested.push(new URL(request.url).search);
    return HttpResponse.json({ items: [] });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  requested.length = 0;
});
afterAll(() => server.close());

function open(url: string) {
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

// The page is a stand-in for now, which asks the API for nothing, but its URL
// still takes the filters.
async function opened() {
  // The file's first wait also covers loading the route tree.
  await screen.findByRole("heading", { name: "Audit Trail" }, { timeout: 5000 });
}

describe("/decisions", () => {
  it("keeps a shared link's filters", async () => {
    const { router, history } = open("/decisions?range=24h&result=deny");
    await opened();

    expect(router.state.location.search).toEqual({ range: "24h", result: "deny" });
    expect(history.length).toBe(1);
  });

  it.each(["2w", "30d"])("drops range=%s from the URL", async (range) => {
    const { router, history } = open(`/decisions?range=${range}`);
    await opened();

    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
  });

  it("drops a bad value from the URL with replace, and keeps the good one", async () => {
    const { router, history } = open("/decisions?result=maybe&entryPoint=hook");
    await opened();

    expect(router.state.location.search).toEqual({ entryPoint: "hook" });
    expect(history.length).toBe(1);
  });

  it("shows a skeleton table, and asks for no decisions", async () => {
    open("/decisions");
    await opened();

    expect(screen.getByRole("grid", { name: "Audit Trail" })).toBeInTheDocument();
    expect(requested).toEqual([]);
  });
});
