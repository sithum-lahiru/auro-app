import { focusManager, onlineManager, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import {
  getDecisionsListMockHandler,
  getDecisionsListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import type { DecisionsFilter } from "../utils/search-params";
import { DecisionListSection } from "./DecisionListSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
// The Section is unmounted before focus and the clock are put back. Left
// mounted, putting focus back refetches its list after the handlers are gone,
// once the real clock is past the test's own.
afterEach(() => {
  cleanup();
  server.resetHandlers();
  focusManager.setFocused(undefined);
  onlineManager.setOnline(true);
  vi.useRealTimers();
});
afterAll(() => server.close());

function renderSection(client = createQueryClient(), filter: DecisionsFilter = {}) {
  const ui = (next: DecisionsFilter) => (
    <QueryClientProvider client={client}>
      <DecisionListSection filter={next} onOpen={() => {}} />
    </QueryClientProvider>
  );
  const { rerender } = render(ui(filter));
  return { setFilter: (next: DecisionsFilter) => rerender(ui(next)) };
}

/** Only the clock is faked, so requests and Testing Library's waits still run. */
function clockAt(time: string) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(time));
}

/** The list answering one row a page, and recording each request's query. */
function recordingList(asked: URLSearchParams[], rowFor: (params: URLSearchParams) => string) {
  return getDecisionsListMockHandler(({ request }) => {
    const params = new URL(request.url).searchParams;
    asked.push(params);
    return params.get("cursor") === "c2" ? page("Second page row") : page(rowFor(params), "c2");
  });
}

function page(reason: string, nextCursor?: string) {
  const items = getDecisionsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, reason }));
  return { items, nextCursor };
}

/** The list answering with a Problem instead of a page. */
function problem(type: string, status: number, title: string) {
  return http.get("*/api/v1/decisions", () =>
    HttpResponse.json({ type, status, title }, { status }),
  );
}

// The console retries a 5xx with backoff; these tests want only the final state.
function noRetry() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  return client;
}

describe("DecisionListSection", () => {
  it("appends the next page below the first on Load more", async () => {
    server.use(
      getDecisionsListMockHandler(({ request }) =>
        new URL(request.url).searchParams.get("cursor") === "c2"
          ? page("Second page row")
          : page("First page row", "c2"),
      ),
    );
    renderSection();

    expect(await screen.findByText("First page row")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByText("Second page row")).toBeInTheDocument();
    expect(screen.getByText("First page row")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("keeps the loaded rows when Load more fails, and retries on Load more", async () => {
    let failNext = true;
    server.use(
      http.get("*/api/v1/decisions", ({ request }) => {
        if (new URL(request.url).searchParams.get("cursor") !== "c2") {
          return HttpResponse.json(page("First page row", "c2"));
        }
        if (failNext) {
          failNext = false;
          return HttpResponse.json(
            { type: "internal", status: 500, title: "Something went wrong on our side." },
            { status: 500 },
          );
        }
        return HttpResponse.json(page("Second page row"));
      }),
    );
    renderSection(noRetry());

    expect(await screen.findByText("First page row")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong on our side.");
    expect(screen.getByText("First page row")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByText("Second page row")).toBeInTheDocument();
  });

  it("keeps the loaded rows when a background refresh fails", async () => {
    let fail = false;
    server.use(
      http.get("*/api/v1/decisions", () =>
        fail
          ? HttpResponse.json(
              { type: "internal", status: 500, title: "Something went wrong on our side." },
              { status: 500 },
            )
          : HttpResponse.json(page("First page row")),
      ),
    );
    const client = noRetry();
    renderSection(client);
    expect(await screen.findByText("First page row")).toBeInTheDocument();

    fail = true;
    await client.refetchQueries(); // what a window refocus does once the data is stale

    await waitFor(() => expect(client.getQueryCache().getAll()[0]?.state.status).toBe("error"));
    expect(screen.getByText("First page row")).toBeInTheDocument();
    expect(screen.queryByText("Something went wrong on our side.")).not.toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no table", async () => {
    server.use(problem("no-role", 403, "The decision list needs the admin or auditor role."));
    renderSection();

    expect(
      await screen.findByText("The decision list needs the admin or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("shows the error state with the Problem's title and a retry, and no status code", async () => {
    server.use(problem("internal", 500, "Something went wrong on our side."));
    renderSection(noRetry());

    expect(await screen.findByText("Something went wrong on our side.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByText(/500/)).not.toBeInTheDocument();
  });

  it("asks for a shorter range from the minute it was picked, on every page", async () => {
    const asked: URLSearchParams[] = [];
    server.use(recordingList(asked, (params) => `From ${params.get("from")}`));
    clockAt("2026-11-27T13:50:00Z");
    const { setFilter } = renderSection();
    expect(await screen.findByText("From null")).toBeInTheDocument();

    // The range starts from when it was picked, not from when the screen opened.
    vi.setSystemTime(new Date("2026-11-27T14:00:30Z"));
    setFilter({ range: "24h" });

    expect(await screen.findByText("From 2026-11-26T14:00:00.000Z")).toBeInTheDocument();
    vi.setSystemTime(new Date("2026-11-27T14:05:00Z"));
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByText("Second page row")).toBeInTheDocument();
    const last = asked.at(-1);
    expect(last?.get("cursor")).toBe("c2");
    expect(last?.get("from")).toBe("2026-11-26T14:00:00.000Z");
    expect(asked.every((params) => !params.has("to"))).toBe(true);
  });

  it("moves a range left open to the minute the tab regains focus, keeping the old rows", async () => {
    const asked: URLSearchParams[] = [];
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/api/v1/decisions", async ({ request }) => {
        const params = new URL(request.url).searchParams;
        asked.push(params);
        if (params.get("from") === "2026-11-27T11:00:00.000Z") await held;
        return HttpResponse.json(page(`From ${params.get("from")}`));
      }),
    );
    clockAt("2026-11-27T09:00:30Z");
    renderSection(createQueryClient(), { range: "1h" });
    expect(await screen.findByText("From 2026-11-27T08:00:00.000Z")).toBeInTheDocument();

    vi.setSystemTime(new Date("2026-11-27T12:00:10Z"));
    focusManager.setFocused(true);

    await waitFor(() =>
      expect(asked.some((params) => params.get("from") === "2026-11-27T11:00:00.000Z")).toBe(true),
    );
    const kept = screen.getByText("From 2026-11-27T08:00:00.000Z");
    expect(kept.closest("[aria-busy]")).toHaveAttribute("aria-busy", "true");
    release();
    const fresh = await screen.findByText("From 2026-11-27T11:00:00.000Z");
    expect(fresh.closest("[aria-busy]")).toHaveAttribute("aria-busy", "false");
    expect(asked.every((params) => !params.has("to"))).toBe(true);
  });

  it("asks again with the same from when the tab regains focus in the same minute", async () => {
    const asked: URLSearchParams[] = [];
    server.use(recordingList(asked, () => "First page row"));
    clockAt("2026-11-27T09:00:30Z");
    renderSection(createQueryClient(), { range: "1h" });
    expect(await screen.findByText("First page row")).toBeInTheDocument();
    expect(asked).toHaveLength(1);

    vi.setSystemTime(new Date("2026-11-27T09:00:50Z"));
    focusManager.setFocused(true);

    await waitFor(() => expect(asked).toHaveLength(2));
    expect(asked.map((params) => params.get("from"))).toEqual([
      "2026-11-27T08:00:00.000Z",
      "2026-11-27T08:00:00.000Z",
    ]);
  });

  it("starts the range again from now when a filter changes", async () => {
    const asked: URLSearchParams[] = [];
    server.use(recordingList(asked, () => "First page row"));
    clockAt("2026-11-27T09:00:30Z");
    const { setFilter } = renderSection(createQueryClient(), { range: "1h" });
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0]?.get("from")).toBe("2026-11-27T08:00:00.000Z");

    // Still on the tab, so no focus. The Result filter changes 45 minutes on.
    vi.setSystemTime(new Date("2026-11-27T09:45:10Z"));
    setFilter({ range: "1h", result: "deny" });

    await waitFor(() => expect(asked).toHaveLength(2));
    expect(asked[1]?.get("result")).toBe("deny");
    expect(asked[1]?.get("from")).toBe("2026-11-27T08:45:00.000Z");
    expect(asked[1]?.has("to")).toBe(false);
  });

  it("moves a range left open to the minute the network comes back", async () => {
    const asked: URLSearchParams[] = [];
    server.use(recordingList(asked, (params) => `From ${params.get("from")}`));
    clockAt("2026-11-27T09:00:30Z");
    renderSection(createQueryClient(), { range: "1h" });
    expect(await screen.findByText("From 2026-11-27T08:00:00.000Z")).toBeInTheDocument();

    vi.setSystemTime(new Date("2026-11-27T12:00:10Z"));
    onlineManager.setOnline(false);
    onlineManager.setOnline(true);

    expect(await screen.findByText("From 2026-11-27T11:00:00.000Z")).toBeInTheDocument();
    expect(asked.at(-1)?.get("from")).toBe("2026-11-27T11:00:00.000Z");
  });

  it("asks the default range with no from and no to", async () => {
    const asked: URLSearchParams[] = [];
    server.use(recordingList(asked, () => "First page row"));
    renderSection();

    expect(await screen.findByText("First page row")).toBeInTheDocument();
    expect(asked[0]?.has("from")).toBe(false);
    expect(asked[0]?.has("to")).toBe(false);
  });

  it("words the empty state from the range, and never says 30 days for a shorter one", async () => {
    server.use(getDecisionsListMockHandler({ items: [] }));
    const { setFilter } = renderSection(createQueryClient(), { range: "1h" });

    expect(await screen.findByText("Nothing in the last hour.")).toBeInTheDocument();
    setFilter({ range: "24h" });
    expect(await screen.findByText("Nothing in the last 24 hours.")).toBeInTheDocument();
    expect(screen.queryByText(/30 days/)).not.toBeInTheDocument();
    setFilter({ range: "24h", result: "deny" });
    expect(
      await screen.findByText("Nothing in the last 24 hours matches these filters."),
    ).toBeInTheDocument();
  });

  it("waits for the answer before saying a new range has nothing", async () => {
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/api/v1/decisions", async ({ request }) => {
        if (new URL(request.url).searchParams.has("from")) await held;
        return HttpResponse.json({ items: [] });
      }),
    );
    const { setFilter } = renderSection();
    expect(await screen.findByText("Nothing in the last 30 days.")).toBeInTheDocument();

    setFilter({ range: "24h" });

    expect(
      await screen.findByRole("progressbar", { name: "Loading decisions" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Nothing in the last/)).not.toBeInTheDocument();
    release();
    expect(await screen.findByText("Nothing in the last 24 hours.")).toBeInTheDocument();
  });

  it("says so when nothing matches", async () => {
    server.use(getDecisionsListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No decisions")).toBeInTheDocument();
    expect(screen.getByText("Nothing in the last 30 days.")).toBeInTheDocument();
  });
});
