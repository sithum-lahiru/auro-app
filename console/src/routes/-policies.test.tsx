import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import {
  getGetSummaryResponseMock,
  getPoliciesGetResponseMock,
  getPoliciesListResponseMock,
} from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

let roles: string[] = [];
const requested: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Priya Nair", roles })),
  http.get("*/api/v1/summary", ({ request }) => {
    requested.push(new URL(request.url).pathname);
    return HttpResponse.json(getGetSummaryResponseMock());
  }),
  http.get("*/api/v1/policies", ({ request }) => {
    requested.push(new URL(request.url).pathname);
    const [base] = getPoliciesListResponseMock().items;
    return HttpResponse.json({
      items: base ? [{ ...base, key: "privacy-act-starter", name: "Privacy Act starter" }] : [],
    });
  }),
  http.get("*/api/v1/policies/:key", ({ request, params }) => {
    requested.push(new URL(request.url).pathname);
    return HttpResponse.json({
      ...getPoliciesGetResponseMock(),
      key: params.key,
      name: "Privacy Act starter",
      status: "active",
      mapsTo: ["Privacy Act"],
      rules: [],
    });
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

const panel = () => screen.queryByRole("region", { name: /Privacy Act starter/ });

describe("/policies", () => {
  it("shows an approver one denied state, and asks for no policies or summary", async () => {
    roles = ["approver"];
    renderAt("/policies");

    // The first wait in the file also covers loading the route tree.
    expect(
      await screen.findByText("Policies needs the admin or auditor role.", {}, { timeout: 5000 }),
    ).toBeInTheDocument();
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(screen.queryByRole("heading", { name: "Policies", level: 1 })).not.toBeInTheDocument();
    expect(requested).toEqual([]);
  });

  it("shows an auditor the screen, with its actions disabled", async () => {
    roles = ["auditor"];
    renderAt("/policies");

    expect(await screen.findByRole("heading", { name: "Policies", level: 1 })).toBeInTheDocument();
    expect(screen.getByText(/^Named sets of rules, applied to people/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "New policy" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Browse Auro library" })).toBeDisabled();
  });
});

describe("/policies?policy=", () => {
  it("opens a row's policy in a new history entry, with its heading focused", async () => {
    roles = ["admin"];
    const user = userEvent.setup();
    const { router, history } = renderAt("/policies");

    const row = (await screen.findByText("Privacy Act starter")).closest<HTMLElement>(
      '[role="row"]',
    );
    if (!row) throw new Error("expected a row");
    await user.click(row);

    await waitFor(() => expect(panel()).toBeInTheDocument());
    expect(router.state.location.search).toEqual({ policy: "privacy-act-starter" });
    expect(history.length).toBe(2);
    expect(await screen.findByText("Maps to Privacy Act")).toBeInTheDocument();
    expect(document.activeElement?.tagName).toBe("H2");

    await user.keyboard("{Escape}");

    await waitFor(() => expect(panel()).not.toBeInTheDocument());
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(3);
    expect(document.activeElement).toBe(row);
  });

  it("closes on Close in a new history entry, with focus back on the row", async () => {
    roles = ["admin"];
    const user = userEvent.setup();
    const { router, history } = renderAt("/policies");

    const row = (await screen.findByText("Privacy Act starter")).closest<HTMLElement>(
      '[role="row"]',
    );
    if (!row) throw new Error("expected a row");
    await user.click(row);
    await screen.findByText("Maps to Privacy Act");

    await user.click(screen.getByRole("button", { name: "Close" }));

    await waitFor(() => expect(panel()).not.toBeInTheDocument());
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(3);
    expect(document.activeElement).toBe(row);
  });

  it("opens the policy a shared link names", async () => {
    roles = ["auditor"];
    renderAt("/policies?policy=privacy-act-starter");

    expect(await screen.findByText("Maps to Privacy Act")).toBeInTheDocument();
    expect(requested).toContain("/api/v1/policies/privacy-act-starter");
  });

  it.each([
    ["no value", "/policies?policy="],
    ["129 characters", `/policies?policy=${"a".repeat(129)}`],
    ["a parent path", "/policies?policy=../summary"],
    ["an encoded parent path", "/policies?policy=%2E%2E/decisions"],
  ])("drops %s with a replace, and never opens the panel", async (_, url) => {
    roles = ["admin"];
    const { router, history } = renderAt(url);

    expect(await screen.findByText("Privacy Act starter")).toBeInTheDocument();
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(1);
    expect(screen.queryByRole("button", { name: "Close" })).not.toBeInTheDocument();
    expect(requested.filter((path) => path.startsWith("/api/v1/policies/"))).toEqual([]);
    expect(requested.filter((path) => path === "/api/v1/summary")).toHaveLength(1);
  });
});
