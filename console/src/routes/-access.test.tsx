import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getGetSummaryResponseMock } from "../shared/api/mocks/index.msw";
import { createAccessService } from "../shared/services/access/access-service";
import { demoState } from "../shared/services/access/demo-data";
import { createQueryClient } from "../shared/services/query-client";

const people = {
  admin: { displayName: "Megan Carter", roles: ["admin"] },
  approver: { displayName: "Jordan Blake", roles: ["approver"] },
  auditor: { displayName: "Paige Nelson", roles: ["auditor"] },
};
let me = people.admin;

// The page keeps its data in one service, so each test gets a fresh one.
const holder = vi.hoisted(() => ({ service: undefined as unknown }));
vi.mock("../shared/services/access/access-service", async (original) => ({
  ...(await original<typeof import("../shared/services/access/access-service")>()),
  get accessService() {
    return holder.service;
  },
}));

const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json(me)),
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
// The page loads on its own, and Astryx with it. Loaded here, so the first test
// doesn't spend its own time on that when the whole suite is running.
beforeAll(async () => {
  await import("../features/access/containers/AccessScreen");
}, 30_000);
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
  it("opens on what nobody has reviewed", async () => {
    renderAt("/access");
    expect(await row("Finance FAQ bot")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Intake agent" })).not.toBeInTheDocument();
  });

  it.each([
    ["/access", "8 not reviewed", /^Not reviewed ?8$/],
    ["/access?tab=approvals", "2 waiting", /^Waiting ?2$/],
  ])("holds the status tabs with the list they change, at %s", async (url, list, tab) => {
    renderAt(url);
    const section = await screen.findByRole("region", { name: list }, slow);
    expect(within(section).getByRole("button", { name: tab, current: true })).toBeVisible();
  });

  it("says on the Approvals tab how many requests are waiting", async () => {
    renderAt("/access");
    expect(
      await screen.findByRole("button", { name: /^Approvals\s?, 2 waiting$/ }, slow),
    ).toBeInTheDocument();
  });

  it("drops a bad value from the URL", async () => {
    const { router } = renderAt("/access?status=nonsense&kind=agents");
    await row("Finance FAQ bot");
    expect(router.state.location.search).toEqual({ kind: "agents" });
  });

  it("narrows the list to one type from the dropdown", async () => {
    const { router, user } = renderAt("/access?status=active");
    await row("Intake agent");
    await user.click(screen.getByRole("combobox", { name: /Type/ }));
    await user.click(await screen.findByRole("option", { name: "MCP servers" }));
    expect(await row("Case system")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Intake agent" })).not.toBeInTheDocument();
    expect(router.state.location.search).toEqual({ status: "active", kind: "servers" });
  });

  it("approves an agent through its owner, tools and a check", async () => {
    const { user } = renderAt("/access");
    await row("Finance FAQ bot");
    await user.click(screen.getByRole("button", { name: "Approve Finance FAQ bot" }));

    const dialog = within(await panel());
    await user.click(dialog.getByRole("button", { name: "Next" }));
    await user.click(dialog.getByRole("switch", { name: /Model Y/ }));
    await user.click(dialog.getByRole("button", { name: "Next" }));
    expect(dialog.getByText("Owner: Adam Miller")).toBeInTheDocument();
    await user.click(dialog.getByRole("button", { name: "Approve" }));

    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Finance FAQ bot" })).not.toBeInTheDocument(),
    );
    await user.click(screen.getByRole("button", { name: /^Approved ?9$/ }));
    expect(within(await row("Finance FAQ bot")).getByText("Model Y")).toBeInTheDocument();
  });

  it("offers to approve or reject what's ticked, under the list", async () => {
    const { user } = renderAt("/access");
    const first = await row("Finance FAQ bot");
    expect(screen.queryByRole("button", { name: "Reject" })).not.toBeInTheDocument();
    await user.click(within(first).getByRole("checkbox"));
    const reject = screen.getByRole("button", { name: "Reject" });
    const follows = first.compareDocumentPosition(reject) & Node.DOCUMENT_POSITION_FOLLOWING;
    expect(follows).toBeTruthy();
  });

  it("needs an owner before going on, when it doesn't know who made the agent", async () => {
    const { items, requests } = demoState();
    holder.service = createAccessService({
      initial: {
        items: items.map((item) =>
          item.id === "doc-scan-client" ? { ...item, createdBy: "Unknown" } : item,
        ),
        requests,
      },
    });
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

    await user.click(await screen.findByRole("button", { name: /^Blocked ?2$/ }, slow));
    expect(within(await row("Intake agent")).getByText("Read too much")).toBeInTheDocument();
  });

  it("lets a person decide a request sent to them", async () => {
    me = people.approver;
    const { user } = renderAt("/access?tab=approvals&open=request-1");
    await user.click(within(await panel()).getByRole("button", { name: "Approve" }));
    expect(await screen.findByRole("button", { name: /^Approved ?2$/ }, slow)).toBeInTheDocument();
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
    expect(screen.queryByRole("button", { name: "New Connector" })).not.toBeInTheDocument();
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
  });

  it("says why a server can't be added, then lets the person go on", async () => {
    const { user } = renderAt("/access?status=active&kind=servers");
    await row("Case system");
    await user.click(screen.getByRole("button", { name: "New Connector" }));
    const dialog = within(await panel());
    expect(dialog.getByRole("button", { name: "Connect" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await user.type(dialog.getByRole("textbox", { name: /^Name/ }), "Case system");
    await user.type(dialog.getByLabelText(/Server address/), "https://new.northwind.example/mcp");
    await user.type(dialog.getByLabelText(/API key/), "not-a-real-key");
    for (const [field, choice] of [
      [/^Owner/, "Laura Bennett"],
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
