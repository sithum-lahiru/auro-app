import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { createAccessService } from "../features/access/services/access-service";
import { routeTree } from "../generated/routeTree.gen";
import { createQueryClient } from "../shared/services/query-client";

const people = {
  admin: { displayName: "Maya Chen", roles: ["admin"] },
  approver: { displayName: "Jordan Blake", roles: ["approver"] },
  auditor: { displayName: "Priya Nair", roles: ["auditor"] },
};
let me = people.admin;

// The page keeps its data in one service, so each test gets a fresh one.
const holder = vi.hoisted(() => ({ service: undefined as unknown }));
vi.mock("../features/access/services/access-service", async (original) => ({
  ...(await original<typeof import("../features/access/services/access-service")>()),
  get accessService() {
    return holder.service;
  },
}));

const server = setupServer(http.get("*/api/v1/me", () => HttpResponse.json(me)));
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
beforeEach(() => {
  me = people.admin;
  holder.service = createAccessService();
});
afterAll(() => server.close());

const slow = { timeout: 5000 };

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

const panel = () => screen.findByRole("dialog", { name: "Access details" }, slow);
const row = async (name: string) =>
  (await screen.findByRole("button", { name }, slow)).closest("tr") as HTMLElement;

describe("/access", () => {
  it("counts what waits for the person in the sidebar, and counts again after a decision", async () => {
    me = people.approver;
    const { user } = renderAt("/access?tab=approvals&open=request-1");
    expect(
      await screen.findByRole(
        "link",
        { name: "Access control, 6 waiting for you", hidden: true },
        slow,
      ),
    ).toBeInTheDocument();
    await user.click(within(await panel()).getByRole("button", { name: "Deny" }));
    expect(
      await screen.findByRole(
        "link",
        { name: "Access control, 5 waiting for you", hidden: true },
        slow,
      ),
    ).toBeInTheDocument();
  });

  it("opens on what nobody has reviewed, and says it's a demo", async () => {
    renderAt("/access");
    expect(await row("Finance FAQ bot")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Intake agent" })).not.toBeInTheDocument();
    expect(screen.getByText("This page is a demo")).toBeInTheDocument();
  });

  it("drops a bad value from the URL", async () => {
    const { router } = renderAt("/access?status=nonsense&kind=agents");
    await row("Finance FAQ bot");
    expect(router.state.location.search).toEqual({ kind: "agents" });
  });

  it("approves an agent through its owner, tools and a check", async () => {
    const { user } = renderAt("/access");
    await row("Finance FAQ bot");
    await user.click(screen.getByRole("button", { name: "Approve Finance FAQ bot" }));

    const dialog = within(await panel());
    await user.click(dialog.getByRole("button", { name: "Next" }));
    await user.click(dialog.getByRole("switch", { name: /Model Y/ }));
    await user.click(dialog.getByRole("button", { name: "Next" }));
    expect(dialog.getByText("Owner: Arjun Mehta")).toBeInTheDocument();
    await user.click(dialog.getByRole("button", { name: "Approve" }));

    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Finance FAQ bot" })).not.toBeInTheDocument(),
    );
    await user.click(screen.getByRole("radio", { name: "Approved, 8" }));
    expect(within(await row("Finance FAQ bot")).getByText("Model Y")).toBeInTheDocument();
  });

  it("needs an owner before going on, when it doesn't know who made the agent", async () => {
    const { user } = renderAt("/access");
    await row("doc-scan-client");
    await user.click(screen.getByRole("button", { name: "Approve doc-scan-client" }));
    expect(within(await panel()).getByRole("button", { name: "Next" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  });

  it("blocks an agent only with a reason, and shows it on the blocked list", async () => {
    const { user } = renderAt("/access?status=active&open=intake-agent");
    await user.click(within(await panel()).getByRole("button", { name: "Block" }));

    const dialog = within(await panel());
    expect(dialog.getByRole("button", { name: "Block" })).toHaveAttribute("aria-disabled", "true");
    await user.type(dialog.getByRole("textbox", { name: /Reason/ }), "Read too much");
    await user.click(dialog.getByRole("button", { name: "Block" }));

    await user.click(await screen.findByRole("radio", { name: "Blocked, 2" }, slow));
    expect(within(await row("Intake agent")).getByText("Read too much")).toBeInTheDocument();
  });

  it("lets a person decide a request sent to them", async () => {
    me = people.approver;
    const { user } = renderAt("/access?tab=approvals&open=request-1");
    await user.click(within(await panel()).getByRole("button", { name: "Approve" }));
    expect(await screen.findByRole("radio", { name: "Approved, 2" }, slow)).toBeInTheDocument();
  });

  it("lets a person read a request sent to others, but not decide it", async () => {
    renderAt("/access?tab=approvals&open=request-1");
    const dialog = within(await panel());
    expect(dialog.getByText(/This was not sent to you/)).toBeInTheDocument();
    expect(dialog.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
  });

  it("offers an auditor nothing to change", async () => {
    me = people.auditor;
    const { user } = renderAt("/access?open=finance-faq-bot");
    const dialog = within(await panel());
    expect(dialog.getByText("Found through")).toBeInTheDocument();
    expect(dialog.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
    expect(dialog.queryByRole("button", { name: "Reject" })).not.toBeInTheDocument();
    await user.click(dialog.getByRole("button", { name: /close/i }));
    expect(screen.queryByRole("button", { name: "Add MCP server" })).not.toBeInTheDocument();
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
  });

  it("says why a server can't be added, then lets the person go on", async () => {
    const { user } = renderAt("/access?status=active&kind=servers");
    await row("Case system");
    await user.click(screen.getByRole("button", { name: "Add MCP server" }));
    const dialog = within(await panel());
    expect(dialog.getByRole("button", { name: "Connect" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await user.type(dialog.getByRole("textbox", { name: /^Name/ }), "Case system");
    await user.type(dialog.getByLabelText(/Server address/), "https://new.northwind.example/mcp");
    await user.type(dialog.getByLabelText(/API key/), "not-a-real-key");
    for (const [field, choice] of [
      [/^Owner/, "Lena Ortiz"],
      [/Where its data is kept/, "Canada"],
    ] as const) {
      await user.click(dialog.getByRole("combobox", { name: field }));
      await user.click(await screen.findByRole("option", { name: choice }));
    }
    await user.click(dialog.getByRole("button", { name: "Connect" }));
    expect(await dialog.findByRole("alert")).toHaveTextContent(
      "An MCP server called Case system already exists.",
    );
  });
});
