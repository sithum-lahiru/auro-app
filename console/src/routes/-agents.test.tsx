import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import {
  getAgentsListResponseMock,
  getGetSummaryResponseMock,
} from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

let roles: string[] = [];
const requested: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Priya Nair", roles })),
  http.get("*/api/v1/summary", () => HttpResponse.json(getGetSummaryResponseMock())),
  http.get("*/api/v1/agents", ({ request }) => {
    const url = new URL(request.url);
    requested.push(url.pathname);
    // The found card asks for observed agents, and finds none here.
    if (url.searchParams.getAll("source").includes("observed")) {
      return HttpResponse.json({ items: [] });
    }
    const [base] = getAgentsListResponseMock().items;
    return HttpResponse.json({ items: base ? [{ ...base, displayName: "Intake assistant" }] : [] });
  }),
  http.get("*/api/v1/mcp-servers", ({ request }) => {
    requested.push(new URL(request.url).pathname);
    return HttpResponse.json({ items: [] });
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
}

describe("/agents", () => {
  // "an approver opens Agents"
  it("shows an approver the denied state, naming admin and auditor, with no request and no grid", async () => {
    roles = ["approver"];
    renderAt("/agents");

    // The first wait also covers loading the route tree.
    expect(
      await screen.findByText(
        "Agents and MCP servers needs the admin or auditor role.",
        {},
        { timeout: 5000 },
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
    expect(requested).toEqual([]);
  });

  it("shows an auditor the registry", async () => {
    roles = ["auditor"];
    renderAt("/agents");

    expect(
      await screen.findByRole("heading", { name: "Agents and MCP servers", level: 1 }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();
  });
});
