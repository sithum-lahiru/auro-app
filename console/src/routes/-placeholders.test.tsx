import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getGetSummaryResponseMock } from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

let roles: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Paige Nelson", roles })),
  http.get("*/api/v1/summary", () => HttpResponse.json(getGetSummaryResponseMock())),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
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

// The placeholder pages (AURO-213), each with its heading and first table.
const pages = [
  { path: "/rules", title: "Rules", table: "Rules" },
  { path: "/decisions", title: "Audit Trail", table: "Audit Trail" },
  { path: "/evidence", title: "Evidence", table: "Evidence" },
  { path: "/microsoft", title: "Microsoft", table: "Copilot Studio · live decisions" },
];

describe.each(pages)("$path", ({ path, title, table }) => {
  // "an approver opens a placeholder".
  it("shows an approver the denied state, naming admin and auditor, and no table", async () => {
    roles = ["approver"];
    renderAt(path);

    // The first wait for each page also covers loading the route tree.
    expect(
      await screen.findByText(`${title} needs the admin or auditor role.`, {}, { timeout: 5000 }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
  });

  it("shows an auditor the page", async () => {
    roles = ["auditor"];
    renderAt(path);

    expect(await screen.findByRole("heading", { name: title, level: 1 })).toBeInTheDocument();
    expect(screen.getByRole("grid", { name: table })).toBeInTheDocument();
  });
});
