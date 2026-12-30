import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render, screen, within } from "@testing-library/react";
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

  it.each(["/decisions", "/evidence", "/policies"])(
    "denies %s to someone who can't read it",
    async (url) => {
      roles = ["approver"];
      renderAt(url);
      expect(await screen.findByText(/needs the admin or auditor role/, {}, slow)).toBeVisible();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    },
  );

  it("opens a record from Audit Trail", async () => {
    const { router, user } = renderAt("/decisions?result=pending");
    const table = await screen.findByRole("table", {}, slow);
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

  it("splits each of Audit Trail's tabs by what it lists", async () => {
    const { router, user } = renderAt("/decisions?result=blocked&range=7d");
    await screen.findByRole("table", {}, slow);
    const bar = (name: string) => within(screen.getByRole("navigation", { name }));
    expect(bar("Status").getAllByRole("button")).toHaveLength(6);

    await user.click(bar("Records").getByRole("button", { name: "Sent for approval" }));
    expect(router.state.location.search).toEqual({ tab: "pending", range: "7d" });
    await user.click(bar("Status").getByRole("button", { name: /^Waiting/ }));
    expect(router.state.location.search).toEqual({
      tab: "pending",
      answer: "waiting",
      range: "7d",
    });
    const rows = within(screen.getByRole("table")).getAllByRole("row").slice(1);
    expect(rows).toHaveLength(2);
    for (const row of rows) expect(row).toHaveTextContent("Waiting");

    // The other results have a tab each, and nothing to split.
    for (const name of ["Allowed", "Blocked", "Flagged", "Changed"]) {
      await user.click(bar("Records").getByRole("button", { name }));
      expect(router.state.location.search).toEqual({ tab: name.toLowerCase(), range: "7d" });
      expect(screen.queryByRole("navigation", { name: "Status" })).not.toBeInTheDocument();
      for (const row of within(screen.getByRole("table")).getAllByRole("row").slice(1)) {
        expect(row).toHaveTextContent(name);
      }
    }
  });

  it("lets an auditor read a pack, and not make one", async () => {
    roles = ["auditor"];
    const { user } = renderAt("/evidence");
    await user.click(await button("1 Sep 2026 to 30 Nov 2026"));
    expect(
      await screen.findByRole("heading", { name: "8. How to check this" }, slow),
    ).toBeVisible();
    expect(screen.queryByRole("button", { name: "Create evidence pack" })).not.toBeInTheDocument();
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

    await user.click(screen.getByRole("button", { name: /^Try .* again$/ }));
    expect(await screen.findByText("Building", {}, slow)).toBeVisible();
    expect(router.state.location.search).toEqual({});
  });

  it("makes a pack, and shows it under All", async () => {
    const { router, user } = renderAt("/evidence?status=ready&create=true");
    const form = await screen.findByRole("dialog", {}, slow);
    await user.click(within(form).getByRole("button", { name: "Create" }));
    expect(await screen.findByText("Building", {}, slow)).toBeVisible();
    expect(router.state.location.search).toEqual({});
  });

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
    expect(await within(panel).findByRole("radio", { name: "Record only" })).toBeChecked();
    expect(router.state.location.search).toEqual({ policy: "card-data" });
    await user.click(within(panel).getByRole("button", { name: "Audit log" }));
    expect(await within(panel).findByText("No card data in AI.")).toBeVisible();
  });

  it("asks why before a policy is switched off", async () => {
    const { user } = renderAt("/policies?policy=approved-models");
    await user.click(await screen.findByRole("radio", { name: "Off" }, slow));
    await user.click(await button("Switch off"));
    expect(await screen.findByText("Say why. It is kept in the audit log.")).toBeVisible();
    await user.type(screen.getByRole("textbox", { name: /Why/ }), "Testing a new model.");
    await user.click(await button("Switch off"));
    expect(await screen.findByRole("radio", { name: "Off" }, slow)).toBeChecked();
  });

  it("shows an auditor a policy with nothing to change it", async () => {
    roles = ["auditor"];
    renderAt("/policies?policy=approved-models&build=change");
    expect(await button("Export")).toBeVisible();
    for (const name of ["Change settings", "Copy and edit", "New policy"]) {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    }
    expect(screen.queryByRole("radio", { name: "Off" })).not.toBeInTheDocument();
  });

  it("counts an item's uses in Inventory", async () => {
    renderAt("/agents?open=intake-agent");
    expect(await screen.findByRole("heading", { name: "Who used it" }, slow)).toBeVisible();
    expect(screen.getByText(/^4 people, \d+ uses\.$/)).toBeVisible();
  });
});

it("keeps the made-up pages out of the product", async () => {
  vi.stubEnv("VITE_DEMO", "");
  renderAt("/evidence?pack=pack-3");
  expect(await screen.findByRole("heading", { name: "Evidence" }, slow)).toBeVisible();
  expect(screen.queryByRole("button", { name: /Create evidence pack/ })).not.toBeInTheDocument();
});
