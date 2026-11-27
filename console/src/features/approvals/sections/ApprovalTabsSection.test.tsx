import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { useState } from "react";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getApprovalsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { createQueryClient } from "../../../shared/services/query-client";
import { ApprovalsScreen } from "../containers/ApprovalsScreen";
import { type ApprovalsSearch, validateApprovalsSearch } from "../utils/search-params";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function approval(id: string, displayName: string, status: ApprovalSummary["status"]) {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    id,
    status,
    actor: { id: `actor-${id}`, type: "agent" as const, displayName },
    onBehalfOf: undefined,
  };
}

const waiting = [
  approval("a1", "Intake assistant", "pending"),
  approval("a2", "Repairs triage", "pending"),
];

/**
 * Answers the approvals list: Waiting, with no statuses, gets `pending`, and a
 * tab with statuses gets `decided`, or the Problem in `refuse`. Keeps each request.
 */
function api(
  options: {
    pending?: { items: ApprovalSummary[]; nextCursor?: string };
    refuse?: { status: number; type: string; title: string };
  } = {},
) {
  const asked: URLSearchParams[] = [];
  server.use(
    http.get("*/api/v1/approvals", ({ request }) => {
      const query = new URL(request.url).searchParams;
      asked.push(query);
      if (!query.has("statuses")) return HttpResponse.json(options.pending ?? { items: waiting });
      if (options.refuse) {
        return HttpResponse.json(options.refuse, { status: options.refuse.status });
      }
      return HttpResponse.json({ items: [approval("d1", "Rent helper", "approved")] });
    }),
  );
  return asked;
}

/** The screen under a host that keeps the search, as the route does with the URL. */
function Hosted({ initial = {} }: { initial?: ApprovalsSearch }) {
  const [search, setSearch] = useState(initial);
  return (
    <ApprovalsScreen
      search={search}
      onTabChange={(tab) => setSearch(validateApprovalsSearch({ tab }))}
      onOpen={(id) => setSearch((prev) => ({ ...prev, approval: id }))}
      onClose={() => setSearch((prev) => ({ ...prev, approval: undefined }))}
      onDecided={() => setSearch((prev) => ({ ...prev, approval: undefined }))}
    />
  );
}

function renderScreen(initial?: ApprovalsSearch) {
  // The console retries a 5xx with backoff; these tests want only the final state.
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <Hosted initial={initial} />
    </QueryClientProvider>,
  );
}

describe("ApprovalTabsSection", () => {
  // "the Waiting count".
  it("shows the Waiting count from the inbox's own request", async () => {
    const asked = api();
    renderScreen();

    const tab = await screen.findByRole("tab", { name: "Waiting, 2" });
    expect(tab).toHaveTextContent("Waiting2");
    expect(await screen.findByText("Repairs triage")).toBeInTheDocument();
    expect(asked).toHaveLength(1);
  });

  // "more than 200 waiting".
  // Unlike the sidebar's badge, the tab shows 0: the spec has it show its count
  // on every tab, and a tab is a view, so 0 says the inbox is empty.
  it("shows 0 when nothing is waiting", async () => {
    api({ pending: { items: [] } });
    renderScreen();

    expect(await screen.findByRole("tab", { name: "Waiting, 0" })).toHaveTextContent("Waiting0");
    expect(await screen.findByText("No pending approvals")).toBeInTheDocument();
  });

  it("shows 200+ when the first pending page has a next cursor", async () => {
    api({ pending: { items: waiting, nextCursor: "c2" } });
    renderScreen();

    expect(await screen.findByRole("tab", { name: "Waiting, 200+" })).toBeInTheDocument();
  });

  // "the Decided tab".
  it("asks for the decided statuses on Decided, and keeps the Waiting count", async () => {
    const user = userEvent.setup();
    const asked = api();
    renderScreen();
    await screen.findByRole("tab", { name: "Waiting, 2" });

    await user.click(screen.getByRole("tab", { name: "Decided" }));

    expect(await screen.findByText("Rent helper")).toBeInTheDocument();
    const decided = asked.filter((query) => query.has("statuses"));
    expect(decided).toHaveLength(1);
    expect(decided[0]?.getAll("statuses")).toEqual(["approved", "denied", "expired", "cancelled"]);
    expect(decided[0]?.has("status")).toBe(false);
    expect(screen.getByRole("tab", { name: "Waiting, 2" })).toBeInTheDocument();
  });

  // "a tab the API can't serve yet".
  it("shows Decided's 503 with its title and a retry, and Waiting still lists", async () => {
    const user = userEvent.setup();
    api({ refuse: { status: 503, type: "unavailable", title: "This list isn't served yet." } });
    renderScreen({ tab: "decided" });

    expect(await screen.findByText("This list isn't served yet.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(await screen.findByRole("tab", { name: "Waiting, 2" })).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Waiting, 2" }));

    expect(await screen.findByText("Repairs triage")).toBeInTheDocument();
  });

  it("shows no count and no error on the tab while the count fails", async () => {
    server.use(
      http.get("*/api/v1/approvals", () =>
        HttpResponse.json(
          { type: "internal", status: 500, title: "Something went wrong on our side." },
          { status: 500 },
        ),
      ),
    );
    renderScreen();

    // The inbox below says it didn't load; the tab says nothing more than its name.
    expect(await screen.findByText("Something went wrong on our side.")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("tab", { name: "Waiting" })).toBeInTheDocument());
    expect(screen.getAllByText("Something went wrong on our side.")).toHaveLength(1);
  });
});
