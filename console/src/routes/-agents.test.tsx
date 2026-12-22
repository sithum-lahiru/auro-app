import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getGetSummaryResponseMock } from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

const slow = { timeout: 10_000 };
let roles: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Paige Nelson", roles })),
  http.get("*/api/v1/summary", () => HttpResponse.json(getGetSummaryResponseMock())),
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
// Loaded here, so the first test doesn't spend its own time on it.
beforeAll(async () => {
  await import("../features/inventory/containers/InventoryScreen");
}, 30_000);
beforeEach(() => {
  roles = ["auditor"];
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
  return { router, user: userEvent.setup() };
}

const row = async (name: string) =>
  (await screen.findByRole("button", { name }, slow)).closest("tr") as HTMLElement;
const names = () =>
  within(screen.getByRole("table", { name: "Inventory" }))
    .getAllByRole("row")
    .slice(1)
    .map((one) => within(one).getAllByRole("button")[0]?.textContent);

describe("/agents", { timeout: 15_000 }, () => {
  it("shows an approver the denied state, naming admin and auditor, with no table", async () => {
    roles = ["approver"];
    renderAt("/agents");
    expect(
      await screen.findByText("Inventory needs the admin or auditor role.", {}, slow),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("opens on the approved agents, with no servers among them", async () => {
    renderAt("/agents");
    expect(await row("Intake agent")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Inventory", level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Case system" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Finance FAQ bot" })).not.toBeInTheDocument();
  });

  it.each([
    ["?status=overdue", "Waitlist letter drafter"],
    ["?status=soon", "Repairs triage"],
    ["?status=new", "Finance FAQ bot"],
    ["?status=blocked", "Rent estimator"],
    ["?platform=claude", "Claude"],
    ["?tab=servers", "Case system"],
  ])("lists what belongs at %s", async (query, name) => {
    renderAt(`/agents${query}`);
    expect(await row(name)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Intake agent" })).not.toBeInTheDocument();
  });

  it("says there are no workflows yet", async () => {
    renderAt("/agents?tab=workflows");
    expect(await screen.findByText("No workflows yet", {}, slow)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Export" })).toHaveAttribute("aria-disabled", "true");
  });

  it("drops a bad value from the URL", async () => {
    const { router } = renderAt("/agents?status=nonsense&platform=microsoft");
    await waitFor(
      () => expect(router.state.location.search).toEqual({ platform: "microsoft" }),
      slow,
    );
  });

  it("sorts by a column's heading", async () => {
    const { user } = renderAt("/agents");
    await row("Intake agent");
    expect(names()).toEqual([...names()].sort());
    await user.click(screen.getByRole("button", { name: /^Users/ }));
    expect(names().at(-1)).toBe("Microsoft 365 Copilot");
    await user.click(screen.getByRole("button", { name: /^Users/ }));
    expect(names()[0]).toBe("Microsoft 365 Copilot");
  });

  it("opens a row's details, and goes from there to Access Control", async () => {
    const { router, user } = renderAt("/agents");
    await user.click(await screen.findByRole("button", { name: "Intake agent" }, slow));
    expect(router.state.location.search).toEqual({ open: "intake-agent" });
    const panel = await screen.findByRole("dialog", { name: "Inventory details" }, slow);
    await user.click(within(panel).getByRole("button", { name: "Open in Access Control" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/access"), slow);
    expect(router.state.location.search).toEqual({ status: "active", open: "intake-agent" });
  });
});
