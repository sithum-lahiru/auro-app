import { focusManager, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { useState } from "react";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { getApprovalsListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { createQueryClient, refetchOnResume } from "../../../shared/services/query-client";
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
  return client;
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

describe("ApprovalsScreen: refresh", () => {
  const second = 1_000;
  const minute = 60_000;

  // What the API lists now. A test changes it to stand for something done elsewhere.
  let pending: ApprovalSummary[];
  let decided: { items: ApprovalSummary[]; nextCursor?: string };
  let failing: boolean;
  // Each request's query, and held answers for a second and third page.
  let asked: URLSearchParams[];
  let holdPage2: Promise<void> | undefined;
  let holdPage3: Promise<void> | undefined;
  let waitingNext: string | undefined;
  let page2Next: string | undefined;

  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    pending = [...waiting];
    decided = { items: [approval("d1", "Rent helper", "approved")] };
    failing = false;
    asked = [];
    holdPage2 = undefined;
    holdPage3 = undefined;
    waitingNext = undefined;
    page2Next = undefined;
    server.use(
      http.get("*/api/v1/approvals", async ({ request }) => {
        const query = new URL(request.url).searchParams;
        asked.push(query);
        if (failing) {
          return HttpResponse.json(
            { type: "internal", status: 500, title: "Something went wrong on our side." },
            { status: 500 },
          );
        }
        if (query.get("cursor") === "c2") {
          await holdPage2;
          const next = query.has("statuses")
            ? approval("d2", "Older helper", "denied")
            : approval("a3", "Next page actor", "pending");
          return HttpResponse.json({ items: [next], nextCursor: page2Next });
        }
        if (query.get("cursor") === "c3") {
          await holdPage3;
          return HttpResponse.json({ items: [approval("a4", "Third page actor", "pending")] });
        }
        if (!query.has("statuses")) {
          return HttpResponse.json({ items: pending, nextCursor: waitingNext });
        }
        return HttpResponse.json(decided);
      }),
    );
  });
  afterEach(() => {
    focusManager.setFocused(undefined);
    vi.useRealTimers();
  });

  const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
  const waitingAsked = () => asked.filter((query) => !query.has("statuses")).length;
  const decidedAsked = () => asked.filter((query) => query.has("statuses")).length;

  // "a decision made elsewhere": the list's half. The sidebar's is in ScreenNavSection.
  it("drops a row decided elsewhere within 10 seconds, with no input", async () => {
    renderScreen();
    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();

    pending = [approval("a2", "Repairs triage", "pending")];
    await tick(10 * second);

    await waitFor(() => expect(screen.queryByText("Intake assistant")).not.toBeInTheDocument());
    expect(screen.getByText("Repairs triage")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Waiting, 1" })).toBeInTheDocument();
  });

  it("updates Waiting's count on another tab", async () => {
    renderScreen({ tab: "decided" });
    expect(await screen.findByRole("tab", { name: "Waiting, 2" })).toBeInTheDocument();

    pending = [approval("a2", "Repairs triage", "pending")];
    decided = { items: [approval("a1", "Intake assistant", "approved"), ...decided.items] };
    await tick(10 * second);

    expect(await screen.findByRole("tab", { name: "Waiting, 1" })).toBeInTheDocument();
    expect(screen.getByText("Intake assistant")).toBeInTheDocument();
  });

  // "a minute passes".
  it("moves a pending row's Waiting on at the next minute, with no data change", async () => {
    vi.setSystemTime(new Date("2026-11-25T14:00:30Z"));
    pending = [
      { ...approval("a1", "Intake assistant", "pending"), requestedAt: "2026-11-25T13:51:00Z" },
    ];
    renderScreen();
    const row = async () =>
      (await screen.findByText("Intake assistant")).closest('[role="row"]') as HTMLElement;
    expect(await row()).toHaveTextContent("9 min");

    await tick(30 * second);

    expect(await row()).toHaveTextContent("10 min");
  });

  it("asks nothing while the tab is hidden, and asks again once it's visible", async () => {
    renderScreen();
    await screen.findByText("Intake assistant");
    const before = asked.length;

    act(() => focusManager.setFocused(false));
    await tick(60 * second);
    expect(asked).toHaveLength(before);

    act(() => focusManager.setFocused(true));
    await waitFor(() => expect(asked.length).toBeGreaterThan(before));
  });

  it("keeps the rows, with no error, when a refresh fails", async () => {
    renderScreen();
    await screen.findByText("Intake assistant");

    failing = true;
    const before = asked.length;
    await tick(10 * second);
    await waitFor(() => expect(asked.length).toBeGreaterThan(before));

    expect(screen.getByText("Intake assistant")).toBeInTheDocument();
    expect(screen.queryByText("Something went wrong on our side.")).not.toBeInTheDocument();
  });

  it("pauses after 15 minutes with no input, and asks once at once on a key press", async () => {
    const client = renderScreen();
    const unsubscribe = refetchOnResume(client);
    await screen.findByText("Intake assistant");

    await tick(15 * minute + second);
    const paused = waitingAsked();
    await tick(5 * minute);
    expect(waitingAsked()).toBe(paused);

    fireEvent.keyDown(document.body);
    await waitFor(() => expect(waitingAsked()).toBe(paused + 1));
    await tick(10 * second);
    await waitFor(() => expect(waitingAsked()).toBe(paused + 2));
    unsubscribe();
  });

  it("stops refreshing Decided once a second page is loaded, and Waiting's count still refreshes", async () => {
    decided = { ...decided, nextCursor: "c2" };
    renderScreen({ tab: "decided" });
    await screen.findByText("Rent helper");
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await screen.findByText("Older helper");

    const decidedBefore = decidedAsked();
    const waitingBefore = waitingAsked();
    await tick(60 * second);

    expect(decidedAsked()).toBe(decidedBefore);
    expect(waitingAsked()).toBeGreaterThan(waitingBefore);
  });

  it("doesn't ask again for Decided with a second page loaded when refresh resumes", async () => {
    decided = { ...decided, nextCursor: "c2" };
    const client = renderScreen({ tab: "decided" });
    const unsubscribe = refetchOnResume(client);
    await screen.findByText("Rent helper");
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await screen.findByText("Older helper");

    await tick(15 * minute + second);
    const decidedBefore = decidedAsked();
    const waitingBefore = waitingAsked();
    fireEvent.keyDown(document.body);

    await waitFor(() => expect(waitingAsked()).toBe(waitingBefore + 1));
    expect(decidedAsked()).toBe(decidedBefore);
    unsubscribe();
  });

  it("cuts Decided back to its first page when it's left with a second page loaded", async () => {
    decided = { ...decided, nextCursor: "c2" };
    renderScreen({ tab: "decided" });
    await screen.findByText("Rent helper");
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await screen.findByText("Older helper");

    fireEvent.click(screen.getByRole("tab", { name: "Waiting, 2" }));
    await screen.findByText("Intake assistant");
    fireEvent.click(screen.getByRole("tab", { name: "Decided" }));
    await screen.findByText("Rent helper");

    expect(screen.queryByText("Older helper")).not.toBeInTheDocument();
    const before = decidedAsked();
    await tick(10 * second);
    await waitFor(() => expect(decidedAsked()).toBeGreaterThan(before));
    expect(screen.queryByText("Older helper")).not.toBeInTheDocument();
  });

  // Waiting's count still watches Waiting's query when the tab is left, so
  // TanStack doesn't cancel a Load more in flight there by itself.
  it("cuts Waiting back to its first page when it's left with a Load more still in flight", async () => {
    let release = () => {};
    holdPage2 = new Promise((resolve) => (release = resolve));
    waitingNext = "c2";
    renderScreen();
    await screen.findByText("Intake assistant");
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));

    fireEvent.click(screen.getByRole("tab", { name: "Decided" }));
    await screen.findByText("Rent helper");
    release();
    await tick(second);
    fireEvent.click(screen.getByRole("tab", { name: "Waiting, 200+" }));
    await screen.findByText("Intake assistant");

    expect(screen.queryByText("Next page actor")).not.toBeInTheDocument();
    const before = waitingAsked();
    await tick(10 * second);
    await waitFor(() => expect(waitingAsked()).toBeGreaterThan(before));
  });

  // The cut must land after the cancel puts back the state from before the
  // fetch. With two pages before it, a revert that landed later would leave two
  // pages. TanStack 5.107.1 also moves the revert state on setQueryData, so
  // this fails only on an upgrade that changes both.
  it("cuts Waiting back to its first page when it's left with a second Load more in flight", async () => {
    let release = () => {};
    holdPage3 = new Promise((resolve) => (release = resolve));
    waitingNext = "c2";
    page2Next = "c3";
    renderScreen();
    await screen.findByText("Intake assistant");
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await screen.findByText("Next page actor");
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));

    fireEvent.click(screen.getByRole("tab", { name: "Decided" }));
    await screen.findByText("Rent helper");
    release();
    await tick(second);
    fireEvent.click(screen.getByRole("tab", { name: "Waiting, 200+" }));
    await screen.findByText("Intake assistant");

    expect(screen.queryByText("Next page actor")).not.toBeInTheDocument();
    expect(screen.queryByText("Third page actor")).not.toBeInTheDocument();
    const before = waitingAsked();
    await tick(10 * second);
    await waitFor(() => expect(waitingAsked()).toBeGreaterThan(before));
  });
});
