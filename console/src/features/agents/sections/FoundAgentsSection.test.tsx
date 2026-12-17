import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getAgentsListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { formatTime } from "../../../shared/utils/format";
import { FoundAgentsSection } from "./FoundAgentsSection";

const firstSeenAt = new Date(2026, 11, 2, 9, 14).toISOString();

/** An observed agent with no display name or key, only `externalId`, as the scenario names. */
function financeBot(externalId = "finance-faq-bot") {
  const [base] = getAgentsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    id: crypto.randomUUID(),
    type: "agent" as const,
    source: "observed" as const,
    displayName: undefined,
    key: undefined,
    externalId,
    owner: undefined,
    firstSeenAt,
  };
}

const asked: URLSearchParams[] = [];
const api = setupServer();
beforeAll(() => api.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  api.resetHandlers();
  asked.length = 0;
});
afterAll(() => api.close());

function answer(resolve: (params: URLSearchParams) => Response) {
  api.use(
    http.get("*/api/v1/agents", ({ request }) => {
      const params = new URL(request.url).searchParams;
      asked.push(params);
      return resolve(params);
    }),
  );
}

const problem = (status: number, title: string) =>
  HttpResponse.json({ type: "x", status, title }, { status });

function renderSection() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <FoundAgentsSection />
    </QueryClientProvider>,
  );
}

describe("FoundAgentsSection", () => {
  // "an agent found but not registered"
  it("asks for observed agents only, and shows each one's name, type and first seen", async () => {
    answer(() => HttpResponse.json({ items: [financeBot()] }));
    renderSection();

    const grid = await screen.findByRole("grid", { name: "Found, not registered" });
    expect(asked[0]?.getAll("source")).toEqual(["observed"]);
    expect(
      within(grid)
        .getAllByRole("columnheader")
        .map((column) => column.textContent),
    ).toEqual(["Name", "Type", "First seen"]);
    const row = within(grid).getByText("finance-faq-bot").closest('[role="row"]');
    if (!(row instanceof HTMLElement)) throw new Error("no row");
    expect(within(row).getByText("Agent")).toBeInTheDocument();
    expect(within(row).getByText(formatTime(firstSeenAt))).toBeInTheDocument();
  });

  // "nothing found"
  it("says every agent seen is registered, with no table, when none are found", async () => {
    answer(() => HttpResponse.json({ items: [] }));
    renderSection();

    expect(await screen.findByText("Every agent Auro has seen is registered.")).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
  });

  it("asks again with the cursor and the observed source, and focuses the first new agent", async () => {
    const user = userEvent.setup();
    answer((params) =>
      params.get("cursor") === "c2"
        ? HttpResponse.json({ items: [financeBot("rent-reminder-bot")] })
        : HttpResponse.json({ items: [financeBot()], nextCursor: "c2" }),
    );
    renderSection();

    await user.click(await screen.findByRole("button", { name: "Load more" }));

    expect(await screen.findByText("rent-reminder-bot")).toBeInTheDocument();
    expect(screen.getByText("finance-faq-bot")).toBeInTheDocument();
    expect(asked[1]?.get("cursor")).toBe("c2");
    expect(asked[1]?.getAll("source")).toEqual(["observed"]);
    await waitFor(() =>
      expect(screen.getByText("rent-reminder-bot").closest('[role="row"]')).toHaveFocus(),
    );
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  // "the found list fails", the card's half. AgentsScreen's test checks the grid's.
  it("shows the error state with Try again when the list fails", async () => {
    answer(() => problem(500, "Auro couldn't read the registry."));
    renderSection();

    expect(await screen.findByText("Auro couldn't read the registry.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no Try again, on 403", async () => {
    answer(() => problem(403, "Agents needs the admin or auditor role."));
    renderSection();

    expect(await screen.findByText("Agents needs the admin or auditor role.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });
});
