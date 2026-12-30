import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { routeTree } from "../generated/routeTree.gen";
import { getGetSummaryResponseMock } from "../shared/api/mocks/index.msw";
import { createQueryClient } from "../shared/services/query-client";

// The pages the demo has over its made-up records. Anything else they asked the API
// for would fail here, since these two requests are the only ones answered.
const slow = { timeout: 10_000 };
let roles: string[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Megan Carter", roles })),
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
  Element.prototype.scrollIntoView ??= () => {};
});
// Loaded here, so the first test doesn't spend its own time on it.
beforeAll(async () => {
  await Promise.all([
    import("../features/demo-overview/containers/DemoOverviewScreen"),
    import("../features/demo-trail/containers/TrailScreen"),
    import("../features/demo-evidence/containers/PacksScreen"),
    import("../features/demo-policies/containers/PolicyScreen"),
  ]);
}, 30_000);
beforeEach(() => {
  roles = ["admin"];
  vi.stubEnv("VITE_DEMO", "true");
});
afterEach(() => vi.unstubAllEnvs());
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
const button = (name: string | RegExp) => screen.findByRole("button", { name }, slow);

describe("the demo's pages", { timeout: 20_000 }, () => {
  it("shows Overview's cards", async () => {
    renderAt("/overview");
    for (const name of ["Waiting for you", "Recent decisions", "Latest policy changes"]) {
      expect(await screen.findByRole("heading", { name }, slow)).toBeInTheDocument();
    }
  });

  it("opens what's waiting from the top of Overview", async () => {
    const { router, user } = renderAt("/overview");
    expect(await screen.findByRole("link", { name: "Review agents (8)" }, slow)).toBeVisible();
    await user.click(screen.getByRole("link", { name: /^Review requests \(\d+\)$/ }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/access"));
    expect(router.state.location.search).toEqual({ tab: "approvals" });
  });

  it("shows an auditor nothing waiting for them", async () => {
    roles = ["auditor"];
    renderAt("/overview");
    expect(await screen.findByRole("heading", { name: "Recent decisions" }, slow)).toBeVisible();
    expect(screen.queryByText("Waiting for you")).not.toBeInTheDocument();
  });

  it.each(["/decisions", "/evidence", "/policies"])(
    "denies %s to someone who can't read it",
    async (url) => {
      roles = ["approver"];
      renderAt(url);
      expect(await screen.findByText(/needs the admin or auditor role/, {}, slow)).toBeVisible();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    },
  );

  it("opens what a card on Overview counts, from anywhere on it", async () => {
    const { user, router } = renderAt("/overview");
    await user.click(await screen.findByText(/^\d+ agents, \d+ MCP servers$/, {}, slow));
    await waitFor(() => expect(router.state.location.pathname).toBe("/agents"));
  });

  it("opens a record from Audit Trail", async () => {
    const { router, user } = renderAt("/decisions?result=pending");
    const table = await screen.findByRole("table", {}, slow);
    // Each heading's text also has what its button does.
    const headings = within(table).getAllByRole("columnheader");
    const order = ["Action taken", "Result", "Entry point", "Policy", "Date & time", "Origin"];
    expect(headings).toHaveLength(order.length);
    order.forEach((name, index) => {
      expect(headings[index]).toHaveTextContent(name);
    });
    const [first] = within(table).getAllByRole("button", { name: "Update a case" });
    if (!first) throw new Error("no request in the last 30 days");
    await user.click(first);
    const panel = await screen.findByRole("dialog", {}, slow);
    expect(within(panel).getByRole("link", { name: "Case updates need approval" })).toBeVisible();
    expect(router.state.location.search).toMatchObject({ result: "pending" });

    expect(within(panel).getByText("Sent for approval")).toBeVisible();
    await user.click(within(panel).getByRole("button", { name: "Copy record ID" }));
    const { record } = router.state.location.search as { record?: string };
    expect(record).toBeTruthy();
    expect(await navigator.clipboard.readText()).toBe(record);
  });

  it("splits Audit Trail by result", async () => {
    const { router, user } = renderAt("/decisions?result=blocked&range=7d");
    await screen.findByRole("table", {}, slow);
    const tabs = within(screen.getByRole("navigation", { name: "Status" }));
    expect(tabs.getAllByRole("button")).toHaveLength(6);

    const results = { Allowed: "allowed", "Sent for approval": "pending", Changed: "changed" };
    for (const [name, result] of Object.entries(results)) {
      await user.click(tabs.getByRole("button", { name: new RegExp(`^${name}`) }));
      expect(router.state.location.search).toEqual({ result, range: "7d" });
      const rows = within(screen.getByRole("table")).getAllByRole("row").slice(1);
      expect(rows.length).toBeGreaterThan(0);
      for (const row of rows) expect(row).toHaveTextContent(name);
    }
    await user.click(tabs.getByRole("button", { name: /^All\W*\d/ }));
    expect(router.state.location.search).toEqual({ range: "7d" });
  });

  it("opens a pack from anywhere on its row, unless it failed", async () => {
    const { router, user } = renderAt("/evidence");
    await button("1 Sep, 2026 to 30 Nov, 2026");
    await user.click(screen.getByRole("cell", { name: "3 Nov, 2026" }));
    expect(router.state.location.search).toEqual({});
    await user.click(screen.getByRole("cell", { name: "1 Dec, 2026" }));
    expect(router.state.location.search).toEqual({ pack: "pack-3" });
  });

  it("lets an auditor read a pack, and not make one", async () => {
    roles = ["auditor"];
    const { user } = renderAt("/evidence");
    await user.click(await button("1 Sep, 2026 to 30 Nov, 2026"));
    expect(
      await screen.findByRole("heading", { name: "8. How to check this" }, slow),
    ).toBeVisible();
    expect(screen.queryByRole("button", { name: "Create New" })).not.toBeInTheDocument();
  });

  it("lists the packs on the open tab, and shows one being made again under All", async () => {
    const { router, user } = renderAt("/evidence");
    const tab = (name: RegExp) =>
      within(screen.getByRole("navigation", { name: "Status" })).getByRole("button", { name });
    const rows = () => screen.getAllByRole("row").length - 1;
    await screen.findByRole("table", {}, slow);
    expect(tab(/^All/)).toHaveTextContent("4");
    expect(tab(/^Ready/)).toHaveTextContent("3");
    expect(rows()).toBe(4);

    await user.click(tab(/^Failed/));
    expect(router.state.location.search).toEqual({ status: "failed" });
    expect(rows()).toBe(1);
    expect(
      within(screen.getByRole("table")).getByRole("button", { name: "Failed" }),
    ).toHaveAccessibleDescription("Auro couldn't read the whole log.");

    await user.click(screen.getByRole("button", { name: /^Try .* again$/ }));
    expect(await screen.findByText("Building", {}, slow)).toBeVisible();
    expect(router.state.location.search).toEqual({});
  });

  it("finds a pack by its period or policy, on every tab", async () => {
    const { router, user } = renderAt("/evidence");
    const search = await screen.findByRole(
      "searchbox",
      { name: "Search by period or policy" },
      slow,
    );
    await user.type(search, "case updates");
    expect(screen.getAllByRole("row")).toHaveLength(2);
    await user.click(screen.getByRole("button", { name: /^Ready/ }));
    expect(router.state.location.search).toEqual({ status: "ready", q: "case updates" });
    await user.clear(search);
    await user.type(search, "Jun 2026");
    expect(screen.getByRole("button", { name: "1 Jun, 2026 to 31 Aug, 2026" })).toBeVisible();
    expect(screen.getAllByRole("row")).toHaveLength(2);
  });

  it("writes the picker's days as every other date, and reads one typed that way", async () => {
    const { user } = renderAt("/evidence?create=true");
    const from = await screen.findByRole("combobox", { name: /^From/ }, slow);
    expect(from).toHaveDisplayValue(/^\d{1,2} [A-Z][a-z]{2}, \d{4}$/);
    await user.clear(from);
    await user.type(from, "3 Nov, 2026");
    await user.tab();
    expect(from).toHaveDisplayValue("3 Nov, 2026");
  });

  it("opens a policy, and a change's audit log, from anywhere on its row on Overview", async () => {
    const { router, user } = renderAt("/overview");
    const active = within(await screen.findByRole("region", { name: "Active policies" }, slow));
    const changes = within(screen.getByRole("region", { name: "Latest policy changes" }));
    expect(changes.getAllByRole("link")).toHaveLength(3);
    for (const link of changes.getAllByRole("link")) {
      expect(link).toHaveAttribute(
        "href",
        expect.stringMatching(/^\/policies\?policy=.+&view=log$/),
      );
    }
    await user.click(active.getByText("Auro library, 4 rules"));
    await waitFor(() => expect(router.state.location.pathname).toBe("/policies"));
    expect(router.state.location.search).toEqual({ policy: "privacy-act-starter" });
  });

  it("lists the newest 8 decisions on Overview, and leaves the search to Audit Trail", async () => {
    renderAt("/overview");
    const card = within(await screen.findByRole("region", { name: "Recent decisions" }, slow));
    expect(card.getAllByRole("row")).toHaveLength(9);
    expect(card.queryByRole("searchbox")).not.toBeInTheDocument();
    expect(card.getByRole("link", { name: "Show all" })).toHaveAttribute("href", "/decisions");
  });

  it("makes a pack, and shows it under All", async () => {
    const { router, user } = renderAt("/evidence?status=ready&create=true");
    const form = await screen.findByRole("dialog", {}, slow);
    await user.click(within(form).getByRole("button", { name: "Create" }));
    expect(await screen.findByText("Building", {}, slow)).toBeVisible();
    expect(router.state.location.search).toEqual({});
  });

  // In the page while the Edit menu is closed too.
  const statusChoice = (name: RegExp) =>
    screen.findByRole("menuitemradio", { name, hidden: true }, slow);

  it("builds a policy from the library, and keeps why", async () => {
    const { router, user } = renderAt("/policies?build=new&library=card-data");
    expect(
      await screen.findByText("This policy has no settings to fill in.", {}, slow),
    ).toBeVisible();
    await user.click(await button("Next"));
    await user.click(await button("Next"));
    await user.click(await button("Save policy"));
    expect(await screen.findByText("Say why. It is kept in the audit log.")).toBeVisible();
    await user.type(screen.getByRole("textbox", { name: /Why/ }), "No card data in AI.");
    await user.click(await button("Save policy"));

    const panel = await screen.findByRole("dialog", {}, slow);
    expect(await statusChoice(/^Record only/)).toBeChecked();
    expect(router.state.location.search).toEqual({ policy: "card-data" });
    await user.click(within(panel).getByRole("button", { name: "Audit log" }));
    expect(await within(panel).findByText("No card data in AI.")).toBeVisible();
  });

  it("opens a policy on its status, with no description", async () => {
    renderAt("/policies?policy=case-updates-need-approval");
    expect(await screen.findByText("Any agent. ", { exact: false }, slow)).toBeInTheDocument();
    expect(screen.queryByText(/^A case lead checks before/)).not.toBeInTheDocument();
  });

  it("asks why before a policy is switched off", async () => {
    const { user } = renderAt("/policies?policy=approved-models");
    await user.click(await button("Status: On"));
    expect(await screen.findByRole("menuitemradio", { name: /^On/ })).toBeChecked();
    await user.click(screen.getByRole("menuitemradio", { name: /^Off/ }));
    await user.click(await button("Switch off"));
    expect(await screen.findByText("Say why. It is kept in the audit log.")).toBeVisible();
    await user.type(screen.getByRole("textbox", { name: /Why/ }), "Testing a new model.");
    await user.click(await button("Switch off"));
    expect(await statusChoice(/^Off/)).toBeChecked();
  });

  it("shows an auditor a policy with nothing to change it", async () => {
    roles = ["auditor"];
    renderAt("/policies?policy=case-updates-need-approval&build=change");
    expect(await button("Export")).toBeVisible();
    expect(screen.getByText("The policy applies to every action it covers.")).toBeVisible();
    for (const name of [/^Status:/, "Change", "Copy and edit", "Create New"]) {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    }
  });

  it("counts an item's uses in Inventory, in their own tab", async () => {
    const { user } = renderAt("/agents?open=intake-agent");
    await user.click(await button("Who used it"));
    expect(screen.getByText(/^4 people, \d+ uses\.$/)).toBeVisible();
  });

  it("keeps an item's review log in its own tab", async () => {
    const { user } = renderAt("/agents?open=applicant-helper");
    const panel = within(await screen.findByRole("dialog", {}, slow));
    expect(panel.queryByText("Checked with the applications team.")).not.toBeInTheDocument();
    await user.click(panel.getByRole("button", { name: "Review log" }));
    expect(panel.getByText("Checked with the applications team.")).toBeVisible();
    expect(panel.queryByText("Can reach")).not.toBeInTheDocument();
  });
});

it("keeps the made-up pages out of the product", async () => {
  vi.stubEnv("VITE_DEMO", "");
  renderAt("/evidence?pack=pack-3");
  expect(await screen.findByRole("heading", { name: "Evidence" }, slow)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Create New" })).not.toBeInTheDocument();
});
