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

describe("/decisions", () => {
  it("opens a shared link with a range as it was sent", async () => {
    const { router, history } = open("/decisions?range=24h&result=deny");

    // The file's first wait also covers loading the route tree, as below.
    expect(await screen.findByText("First row", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "24 h" })).toBeChecked();
    expect(router.state.location.search).toEqual({ range: "24h", result: "deny" });
    expect(history.length).toBe(1);
    const last = new URLSearchParams(requested.at(-1));
    expect(last.get("result")).toBe("deny");
    expect(last.get("from")).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00\.000Z$/);
    expect(last.has("to")).toBe(false);
  });

  it.each(["2w", "30d"])("drops range=%s from the URL, and shows 30 days", async (range) => {
    const { router, history } = open(`/decisions?range=${range}`);

    expect(await screen.findByText("First row")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "30 d" })).toBeChecked();
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
    expect(requested.every((search) => !search.includes("from"))).toBe(true);
  });

  it("has a header line that names no vendor, and a disabled Export to SIEM", async () => {
    open("/decisions");

    expect(await screen.findByText("First row")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Every decision from the gateway, live hooks and activity checks, in one place.",
      ),
    ).toBeInTheDocument();
    const header = screen.getByRole("heading", { name: "Audit trail" }).closest("header");
    expect(header).not.toHaveTextContent(/microsoft|copilot|purview|openai/i);
    expect(screen.getByRole("button", { name: "Export to SIEM" })).toBeDisabled();
  });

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
