import { focusManager, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { delay, HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { getGetSummaryQueryKey } from "../../../shared/api/client";
import {
  getApprovalsListMockHandler,
  getApprovalsListResponseMock,
  getGetSummaryResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { SummaryTilesSection } from "./SummaryTilesSection";

// Vitest runs in America/Los_Angeles (vitest.config.ts): PST is UTC-8.
const at = (day: number, h: number, m: number, s: number) => new Date(2026, 10, day, h, m, s);

type Asked = { from: string | null; to: string | null };
let asked: Asked[] = [];
let decisions: Record<string, number> = {};

function counts(all: number, blocked = 0) {
  return { all, blocked, rerouted: 0, flagged: 0, pending: 0 };
}

const server = setupServer(
  http.get("*/api/v1/summary", ({ request }) => {
    const params = new URL(request.url).searchParams;
    const span = { from: params.get("from"), to: params.get("to") };
    asked.push(span);
    const body = getGetSummaryResponseMock({
      decisions: counts(decisions[span.from ?? ""] ?? 0, 2),
      approvalsWaiting: 1,
      aiInUse: { apps: 3, agents: 2, vendorAgents: 1 },
    });
    return HttpResponse.json(body);
  }),
  getApprovalsListMockHandler({ items: [] }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  asked = [];
  decisions = {};
  vi.useRealTimers();
  focusManager.setFocused(undefined);
});
afterAll(() => server.close());

function renderSection(client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <SummaryTilesSection />
    </QueryClientProvider>,
  );
  return client;
}

// Only Date is faked, so MSW and waitFor keep real timers.
function setClock(clock: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(clock);
}

/** A focus the way the browser's visibilitychange reports it, after a hide. */
async function regainFocus() {
  await act(async () => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
}

/** A page of one pending approval, requested at `requestedAt`. */
function pendingPage(requestedAt: string, nextCursor?: string) {
  const items = getApprovalsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, status: "pending" as const, requestedAt }));
  return { items, nextCursor };
}

const endsAt = (iso: string) => asked.filter((span) => span.to === iso);
const tile = (label: string) => screen.getByText(label).closest("p");

describe("SummaryTilesSection", () => {
  it("shows the four tiles, with the change on yesterday", async () => {
    setClock(at(25, 13, 59, 30));
    decisions = { "2026-11-25T08:00:00.000Z": 30, "2026-11-24T08:00:00.000Z": 24 };
    renderSection();

    expect(await screen.findByText("+25%")).toBeInTheDocument();
    expect(tile("AI decisions today")).toHaveTextContent("30AI decisions today+25% vs yesterday");
    expect(tile("Blocked today, with a reason")).toHaveTextContent("2");
    expect(tile("Waiting for a person")).toHaveTextContent("1");
    expect(tile("AI in use: apps, agents, vendor agents")).toHaveTextContent("6");
    expect(asked).toEqual(
      expect.arrayContaining([
        { from: "2026-11-25T08:00:00.000Z", to: "2026-11-25T22:00:00.000Z" },
        { from: "2026-11-24T08:00:00.000Z", to: "2026-11-24T22:00:00.000Z" },
      ]),
    );
  });

  it("keeps the spans equal when the summary is invalidated later", async () => {
    setClock(at(25, 13, 59, 30));
    const client = renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    vi.setSystemTime(at(25, 16, 0, 0));
    await act(() => client.invalidateQueries({ queryKey: getGetSummaryQueryKey() }));
    await waitFor(() => expect(asked).toHaveLength(4));

    expect(endsAt("2026-11-25T22:00:00.000Z")).toHaveLength(2);
    expect(endsAt("2026-11-24T22:00:00.000Z")).toHaveLength(2);
  });

  it("shows a later minute's numbers, keeping the last ones while they load and when they fail", async () => {
    setClock(at(25, 13, 59, 30));
    decisions = { "2026-11-25T08:00:00.000Z": 30 };
    renderSection();
    await waitFor(() => expect(tile("AI decisions today")).toHaveTextContent("30"));

    server.use(
      http.get("*/api/v1/summary", async () => {
        await delay(100);
        return HttpResponse.json(getGetSummaryResponseMock({ decisions: counts(31) }));
      }),
    );
    vi.setSystemTime(at(25, 15, 59, 30));
    await regainFocus();
    expect(tile("AI decisions today")).toHaveTextContent("30");
    expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
    await waitFor(() => expect(tile("AI decisions today")).toHaveTextContent("31"));

    let failed = false;
    const title = "Pick a range that ends after it starts.";
    server.use(
      http.get("*/api/v1/summary", () => {
        failed = true;
        return HttpResponse.json({ type: "invalid-request", status: 400, title }, { status: 400 });
      }),
    );
    vi.setSystemTime(at(25, 16, 59, 30));
    await regainFocus();
    await waitFor(() => expect(failed).toBe(true));
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(tile("AI decisions today")).toHaveTextContent("31");
    expect(screen.queryByText(title)).not.toBeInTheDocument();
  });

  it("after midnight, shows a spinner and then the error, never the old day's numbers", async () => {
    setClock(at(25, 23, 58, 30));
    decisions = { "2026-11-25T08:00:00.000Z": 30 };
    renderSection();
    await waitFor(() => expect(tile("AI decisions today")).toHaveTextContent("30"));

    const title = "The summary needs the admin or auditor role.";
    server.use(
      http.get("*/api/v1/summary", async () => {
        await delay(100);
        return HttpResponse.json({ type: "no-role", status: 403, title }, { status: 403 });
      }),
    );
    vi.setSystemTime(at(26, 0, 20, 0));
    await regainFocus();
    expect(screen.getByRole("progressbar")).toBeInTheDocument();
    expect(screen.queryByText("AI decisions today")).not.toBeInTheDocument();
    expect(await screen.findByText(title)).toBeInTheDocument();
    expect(screen.queryByText("AI decisions today")).not.toBeInTheDocument();
  });

  it("takes a new now on focus in a later minute, and asks only the new spans", async () => {
    setClock(at(25, 13, 59, 30));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    vi.setSystemTime(at(25, 15, 59, 30));
    await regainFocus();
    await waitFor(() => expect(asked).toHaveLength(4));

    expect(endsAt("2026-11-26T00:00:00.000Z")).toEqual([
      { from: "2026-11-25T08:00:00.000Z", to: "2026-11-26T00:00:00.000Z" },
    ]);
    expect(endsAt("2026-11-25T00:00:00.000Z")).toEqual([
      { from: "2026-11-24T08:00:00.000Z", to: "2026-11-25T00:00:00.000Z" },
    ]);
    expect(endsAt("2026-11-25T22:00:00.000Z")).toHaveLength(1);
  });

  it("asks both spans again on a focus in the same minute", async () => {
    setClock(at(25, 14, 0, 10));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    vi.setSystemTime(at(25, 14, 0, 50));
    await regainFocus();
    await waitFor(() => expect(asked).toHaveLength(4));

    expect(endsAt("2026-11-25T22:01:00.000Z")).toHaveLength(2);
    expect(endsAt("2026-11-24T22:01:00.000Z")).toHaveLength(2);
  });

  it("asks nothing when the page is hidden", async () => {
    setClock(at(25, 14, 0, 10));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    vi.setSystemTime(at(25, 15, 0, 0));
    await act(async () => focusManager.setFocused(false));
    await act(() => new Promise((resolve) => setTimeout(resolve, 200)));

    expect(asked).toHaveLength(2);
  });

  // A call earlier in the minute counts, and the spans end after they start
  // just after midnight and run to the next one just before it.
  it.each([
    ["at 14:00:50", at(25, 14, 0, 50), "25T08:00", "25T22:01", "24T08:00", "24T22:01"],
    ["just after midnight", at(25, 0, 0, 30), "25T08:00", "25T08:01", "24T08:00", "24T08:01"],
    ["just before midnight", at(25, 23, 59, 30), "25T08:00", "26T08:00", "24T08:00", "25T08:00"],
  ])("asks the right spans when opened %s", async (_, clock, ...ends) => {
    setClock(clock);
    renderSection();

    expect(await screen.findByText("AI decisions today")).toBeInTheDocument();
    const iso = (end: string | undefined) => `2026-11-${end}:00.000Z`;
    expect(asked).toEqual([
      { from: iso(ends[0]), to: iso(ends[1]) },
      { from: iso(ends[2]), to: iso(ends[3]) },
    ]);
  });

  it("shows no change line with nothing yesterday", async () => {
    setClock(at(25, 13, 59, 30));
    decisions = { "2026-11-25T08:00:00.000Z": 30 };
    renderSection();

    await waitFor(() => expect(asked).toHaveLength(2));
    await waitFor(() => expect(tile("AI decisions today")).toHaveTextContent("30"));
    expect(screen.queryByText(/vs yesterday/)).not.toBeInTheDocument();
  });

  it("shows the oldest pending approval's age on the waiting tile", async () => {
    setClock(at(25, 14, 0, 0));
    server.use(
      getApprovalsListMockHandler(({ request }) =>
        new URL(request.url).searchParams.get("cursor") === "c2"
          ? pendingPage("2026-11-25T21:39:00.000Z")
          : pendingPage("2026-11-25T21:59:00.000Z", "c2"),
      ),
    );
    renderSection();

    await waitFor(() => expect(tile("Waiting for a person")).toHaveTextContent("oldest 21 min"));
  });

  it("reads the oldest's age as a span, in mono", async () => {
    // 14:00 in the suite's zone is 22:00 UTC, so 19:00 UTC was 3 hours before.
    setClock(at(25, 14, 0, 0));
    server.use(getApprovalsListMockHandler(pendingPage("2026-11-25T19:00:00.000Z")));
    renderSection();

    await waitFor(() => expect(tile("Waiting for a person")).toHaveTextContent("oldest 3 hr"));
    expect(screen.getByText("3 hr")).toHaveClass("font-mono");
  });

  it("shows the Problem's title when today's summary fails", async () => {
    server.use(
      http.get("*/api/v1/summary", () =>
        HttpResponse.json(
          { type: "no-role", status: 403, title: "The summary needs the admin or auditor role." },
          { status: 403 },
        ),
      ),
    );
    renderSection();

    expect(
      await screen.findByText("The summary needs the admin or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByText("AI decisions today")).not.toBeInTheDocument();
  });
});

describe("SummaryTilesSection: refresh", () => {
  const second = 1_000;
  const minute = 60_000;

  // Every timer is fake here, so the refresh and the idle limit run on the
  // test's clock. Real time still moves it, so MSW and waitFor work.
  function startClock(clock: Date) {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(clock);
  }
  const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

  it("takes a new now at a refresh in a later minute", async () => {
    startClock(at(25, 13, 59, 55));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    await tick(10 * second);

    await waitFor(() => expect(endsAt("2026-11-25T22:01:00.000Z")).toHaveLength(1));
    expect(endsAt("2026-11-24T22:01:00.000Z")).toHaveLength(1);
  });

  // "a new approval": the tile's half. The banner's is in PendingBannerSection.
  it("shows a new approval on the waiting tile within 10 seconds, asking the same spans again", async () => {
    let waiting = 0;
    server.use(
      http.get("*/api/v1/summary", ({ request }) => {
        const params = new URL(request.url).searchParams;
        asked.push({ from: params.get("from"), to: params.get("to") });
        return HttpResponse.json(getGetSummaryResponseMock({ approvalsWaiting: waiting }));
      }),
    );
    startClock(at(25, 14, 0, 10));
    renderSection();
    await waitFor(() => expect(tile("Waiting for a person")).toHaveTextContent("0"));

    waiting = 1;
    await tick(10 * second);

    await waitFor(() => expect(tile("Waiting for a person")).toHaveTextContent("1"));
    expect(endsAt("2026-11-25T22:01:00.000Z")).toHaveLength(2);
  });

  it("keeps the numbers, with no error, when a refresh fails", async () => {
    startClock(at(25, 14, 0, 10));
    decisions = { "2026-11-25T08:00:00.000Z": 30 };
    const client = renderSection();
    client.setDefaultOptions({ queries: { retry: false } });
    await waitFor(() => expect(tile("AI decisions today")).toHaveTextContent("30"));

    server.use(
      http.get("*/api/v1/summary", () => {
        asked.push({ from: null, to: null });
        return HttpResponse.json(
          { type: "internal", status: 500, title: "Down." },
          { status: 500 },
        );
      }),
    );
    const before = asked.length;
    await tick(10 * second);
    await waitFor(() => expect(asked.length).toBeGreaterThan(before));

    expect(tile("AI decisions today")).toHaveTextContent("30");
    expect(screen.queryByText("Down.")).not.toBeInTheDocument();
  });

  // "the oldest age moves". The tab is hidden, so the refresh clock stays put
  // and only the minute moves the age.
  it("moves the oldest age on at the next minute, with no data change and no refresh", async () => {
    startClock(at(25, 14, 0, 30));
    server.use(getApprovalsListMockHandler(pendingPage("2026-11-25T21:51:00.000Z")));
    renderSection();
    await waitFor(() => expect(tile("Waiting for a person")).toHaveTextContent("oldest 9 min"));
    const before = asked.length;

    act(() => focusManager.setFocused(false));
    await tick(30 * second);

    await waitFor(() => expect(tile("Waiting for a person")).toHaveTextContent("oldest 10 min"));
    expect(asked).toHaveLength(before);
  });

  it("asks nothing while the tab is hidden", async () => {
    startClock(at(25, 14, 0, 10));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    act(() => focusManager.setFocused(false));
    await tick(60 * second);

    expect(asked).toHaveLength(2);
  });

  it("asks nothing from minute 15 with no input", async () => {
    startClock(at(25, 14, 0, 10));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));

    await tick(15 * minute + second);
    const paused = asked.length;
    await tick(5 * minute);

    expect(asked).toHaveLength(paused);
  });

  it("takes a new now at once when refresh resumes after idle", async () => {
    startClock(at(25, 14, 0, 10));
    renderSection();
    await waitFor(() => expect(asked).toHaveLength(2));
    await tick(20 * minute + 20 * second);
    expect(endsAt("2026-11-25T22:21:00.000Z")).toHaveLength(0);

    fireEvent.keyDown(document.body);

    await waitFor(() => expect(endsAt("2026-11-25T22:21:00.000Z")).toHaveLength(1));
    expect(endsAt("2026-11-24T22:21:00.000Z")).toHaveLength(1);
  });
});
