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

  it("searches the requests, and keeps the search in the URL", async () => {
    const { router, user } = renderAt("/access?tab=approvals");
    const search = await screen.findByRole("searchbox", { name: "Search by tool or agent" }, slow);
    const table = () => within(screen.getByRole("table", { name: "Approval requests" }));
    expect(table().getAllByRole("button", { name: "Update a case" })).toHaveLength(2);
    await user.type(search, "zzz");
    expect(screen.getByRole("heading", { name: "No request matches that search" })).toBeVisible();
    expect(router.state.location.search).toEqual({ tab: "approvals", q: "zzz" });
    await user.clear(search);
    await user.type(search, "INTAKE");
    expect(table().getAllByRole("button", { name: "Update a case" })).toHaveLength(2);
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
    // Back is beside the main button, and keeps what was chosen.
    await user.click(dialog.getByRole("button", { name: "Back" }));
    expect(dialog.getByRole("switch", { name: /Model Y/ })).toBeChecked();
    await user.click(dialog.getByRole("button", { name: "Next" }));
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

  it("goes back to the agent when blocking it is cancelled", async () => {
    const { user } = renderAt("/access?status=active&open=intake-agent");
    await user.click(within(await panel()).getByRole("button", { name: "Block" }));
    const dialog = within(await panel());
    expect(dialog.getByText(/Nobody can use it through Auro/)).toBeInTheDocument();
    await user.click(dialog.getByRole("button", { name: "Cancel" }));

    expect(dialog.getByRole("button", { name: "Audit log" })).toBeInTheDocument();
    expect(dialog.queryByRole("textbox", { name: /Reason/ })).not.toBeInTheDocument();
  });

  it("says how many agents a server's block would affect", async () => {
    const { user } = renderAt("/access?status=active&open=housing-register");
    await user.click(within(await panel()).getByRole("button", { name: "Block" }));
    expect(within(await panel()).getByText("1 agent in use")).toBeInTheDocument();
  });

  it("keeps the main button at the right end", async () => {
    const { user } = renderAt("/access?open=finance-faq-bot");
    const after = (first: HTMLElement, second: HTMLElement) =>
      first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING;
    const isLast = async (other: string, main: string) => {
      const dialog = within(await panel());
      const button = (name: string) => dialog.getByRole("button", { name });
      expect(after(button(other), button(main))).toBeTruthy();
    };
    await isLast("Reject", "Approve");
    await user.click(within(await panel()).getByRole("button", { name: "Reject" }));
    await isLast("Cancel", "Reject");
  });

  it("keeps a server's connection on its own tab, with the button to edit it", async () => {
    const { user } = renderAt("/access?status=active&open=case-system");
    const dialog = within(await panel());
    expect(dialog.queryByText("Server address")).not.toBeInTheDocument();
    expect(dialog.queryByRole("button", { name: "Edit connection" })).not.toBeInTheDocument();

    await user.click(dialog.getByRole("button", { name: "Connection" }));
    expect(dialog.getByText("https://cases.northwind.example/mcp")).toBeInTheDocument();
    expect(dialog.queryByRole("button", { name: "Block" })).not.toBeInTheDocument();
    await user.click(dialog.getByRole("button", { name: "Edit connection" }));
    expect(await dialog.findByLabelText(/Server address/)).toHaveValue(
      "https://cases.northwind.example/mcp",
    );
  });

  it("titles a server's tools, and the agents that may use it", async () => {
    const { user } = renderAt("/access?status=active&open=case-system");
    const dialog = within(await panel());
    await user.click(dialog.getByRole("button", { name: "Tools" }));
    expect(dialog.getByRole("heading", { name: "Available tools" })).toBeInTheDocument();
    expect(dialog.getByRole("heading", { name: "Agents that may use it" })).toBeInTheDocument();
    expect(dialog.getByText("Personal info. A person approves each use")).toBeInTheDocument();
    expect(dialog.getByText("2 of 3 tools")).toBeInTheDocument();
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
    expect(screen.queryByRole("button", { name: "Create New" })).not.toBeInTheDocument();
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
  });

  it("says why a server can't be added, then lets the person go on", async () => {
    const { user } = renderAt("/access?status=active&kind=servers");
    await row("Case system");
    await user.click(screen.getByRole("button", { name: "Create New" }));
    const dialog = within(await panel());
    // It asks what to add first, and shows no form until that's chosen.
    expect(dialog.queryByRole("textbox")).not.toBeInTheDocument();
    expect(dialog.queryByRole("button", { name: "Connect" })).not.toBeInTheDocument();
    await user.click(dialog.getByRole("combobox", { name: "What do you want to add?" }));
    await user.click(await screen.findByRole("option", { name: "MCP server" }));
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
    const alert = await dialog.findByRole("alert");
    expect(alert).toHaveTextContent("This name is taken");
    expect(alert).toHaveTextContent("An MCP server called Case system already exists.");
    expect(dialog.getByRole("button", { name: "Failed" })).toHaveAttribute("aria-disabled", "true");
    // It types a whole form, which is slow while the full suite is running.
  }, 15_000);

  it("fills in made-up details that connect", async () => {
    const { user } = renderAt("/access?status=active&kind=servers");
    await row("Case system");
    await user.click(screen.getByRole("button", { name: "Create New" }));
    const dialog = within(await panel());
    await user.click(dialog.getByRole("combobox", { name: "What do you want to add?" }));
    await user.click(await screen.findByRole("option", { name: "MCP server" }));
    expect(dialog.getByLabelText("API key")).toHaveAccessibleDescription(
      "This demo doesn't send or keep it. Don't type a real one.",
    );
    await user.click(dialog.getByRole("button", { name: "Fill dummy data" }));
    await user.click(dialog.getByRole("button", { name: "Connect" }));
    expect(await dialog.findByText("Connected. 3 tools found.")).toBeInTheDocument();

    // A tool can touch several kinds of data. They're kept in the order they're listed.
    const tool = dialog.getByRole("checkbox", { name: "Read a document" });
    await user.click(dialog.getByText("Opens one document"));
    expect(tool).toBeChecked();
    expect(dialog.getByRole("button", { name: "Finish" })).toHaveAttribute("aria-disabled", "true");
    const kinds = within(dialog.getByRole("group", { name: "Kinds of data in Read a document" }));
    await user.click(kinds.getByRole("checkbox", { name: "Internal" }));
    await user.click(kinds.getByRole("checkbox", { name: "Personal info" }));
    expect(tool).toBeChecked();
    await user.click(dialog.getByRole("button", { name: "Finish" }));
    // Its own panel opens once it's added.
    await user.click(await dialog.findByRole("button", { name: "Tools" }));
    expect(dialog.getByText("Personal info, Internal")).toBeInTheDocument();
  });

  it("closes a form on a click outside, and keeps what was typed", async () => {
    const { router, user } = renderAt("/access?status=active&kind=servers");
    await row("Case system");
    await user.click(screen.getByRole("button", { name: "Create New" }));
    const drawer = await panel();
    const dialog = within(drawer);
    expect(dialog.getByRole("heading", { name: "Add Connector" })).toBeInTheDocument();
    await user.click(dialog.getByRole("combobox", { name: "What do you want to add?" }));
    await user.click(await screen.findByRole("option", { name: "MCP server" }));
    await user.type(dialog.getByRole("textbox", { name: /^Name/ }), "Lease files");
    // A press on the dimmed page lands on the dialog itself, not on what's in it.
    await user.click(drawer);
    await waitFor(() => expect(drawer).not.toHaveAttribute("open"));
    expect(router.state.location.pathname).toBe("/access");
    await user.click(screen.getByRole("button", { name: "Create New" }));
    const again = within(await panel());
    expect(again.getByRole("textbox", { name: /^Name/ })).toHaveValue("Lease files");
  });
});
