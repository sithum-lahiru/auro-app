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
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Paige Nelson", roles })),
  http.get("*/api/v1/summary", ({ request }) => {
    requested.push(new URL(request.url).pathname);
    return HttpResponse.json(getGetSummaryResponseMock());
  }),
  http.get("*/api/v1/policies", ({ request }) => {
    requested.push(new URL(request.url).pathname);
    const [base] = getPoliciesListResponseMock().items;
    return HttpResponse.json({
      items: base
        ? [{ ...base, key: "privacy-act-starter", name: "Privacy Act starter", status: "active" }]
        : [],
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
beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
  // jsdom has <dialog> but not these, which the side panel opens and closes with.
  HTMLDialogElement.prototype.showModal ??= function showModal(this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close ??= function close(this: HTMLDialogElement) {
    this.open = false;
  };
});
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

const panel = () => screen.queryByRole("dialog", { name: "Policy details" });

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

  it("shows an auditor the screen, with New Policy disabled", async () => {
    roles = ["auditor"];
    renderAt("/policies");

    expect(await screen.findByRole("heading", { name: "Policies", level: 1 })).toBeInTheDocument();
    // Astryx's disabled button stays reachable, so a keyboard finds it.
    expect(await screen.findByRole("button", { name: "New Policy" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  });
});

describe("/policies filters", () => {
  it("puts a tab in the URL with a replace, and leaves the default out", async () => {
    roles = ["admin"];
    const user = userEvent.setup();
    const { router, history } = renderAt("/policies");

    await user.click(await screen.findByRole("button", { name: "Auro Library" }));
    await waitFor(() => expect(router.state.location.search).toEqual({ tab: "library" }));

    await user.click(screen.getByRole("button", { name: "Your Policies" }));
    await waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(history.length).toBe(1);
  });
});

describe("/policies?policy=", () => {
  it("opens a policy from its name in a new history entry, and closes on Escape", async () => {
    roles = ["admin"];
    const user = userEvent.setup();
    const { router, history } = renderAt("/policies");

    await user.click(await screen.findByRole("button", { name: "Privacy Act starter" }));

    await waitFor(() => expect(panel()).toBeInTheDocument());
    expect(router.state.location.search).toEqual({ policy: "privacy-act-starter" });
    expect(history.length).toBe(2);
    expect(await screen.findByText("Maps to Privacy Act")).toBeInTheDocument();

    await user.keyboard("{Escape}");

    await waitFor(() => expect(panel()).not.toBeInTheDocument());
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(3);
  });

  it("closes on Close in a new history entry", async () => {
    roles = ["admin"];
    const user = userEvent.setup();
    const { router, history } = renderAt("/policies");

    await user.click(await screen.findByRole("button", { name: "Privacy Act starter" }));
    await screen.findByText("Maps to Privacy Act");

    await user.click(screen.getByRole("button", { name: "Close" }));

    await waitFor(() => expect(panel()).not.toBeInTheDocument());
    expect(router.state.location.search).toEqual({});
    expect(history.length).toBe(3);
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
