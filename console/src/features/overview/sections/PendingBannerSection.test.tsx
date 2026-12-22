import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { createRef, useState } from "react";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import {
  getApprovalsListMockHandler,
  getApprovalsListResponseMock,
  getDecisionsGetMockHandler,
  getGetMeMockHandler,
} from "../../../shared/api/mocks/index.msw";
import type { Role } from "../../../shared/api/model";
import { meQueryOptions } from "../../../shared/hooks/use-me-query";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { createQueryClient } from "../../../shared/services/query-client";
import { PendingBannerSection } from "./PendingBannerSection";

const ids = {
  nine: "00000000-0000-4000-8000-000000000009",
  ten: "00000000-0000-4000-8000-000000000010",
  eleven: "00000000-0000-4000-8000-000000000011",
};

/** A pending approval asked at `hour` this morning, by the case update assistant. */
function pending(id: string, hour: number, displayName = "Case update assistant"): ApprovalSummary {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    id,
    status: "pending",
    requestedAt: `2026-11-25T${String(hour).padStart(2, "0")}:00:00.000Z`,
    actor: { id: "a1", type: "agent", displayName },
    onBehalfOf: { id: "u1", type: "person", displayName: "D. Patel" },
    action: "export",
    resource: { id: "r1", type: "data_source", displayName: "Tenant arrears" },
    // In the viewer's pool, an hour before it expires, so only the role can hide the buttons.
    expiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
    canDecide: true,
  };
}

// Each answered request's path, so a test can wait for the list's answer.
const answered: string[] = [];
const server = setupServer(getDecisionsGetMockHandler());
server.events.on("request:end", ({ request }) => answered.push(new URL(request.url).pathname));
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  answered.length = 0;
});
afterAll(() => server.close());

type Options = { selectedId?: string; onOpen?: (id: string) => void };

/** The Section with the panel's slot beside it, as the Container has it. */
function Host({ selectedId, onOpen = () => {} }: Options) {
  const [slot, setSlot] = useState<HTMLDivElement | null>(null);
  return (
    <>
      <PendingBannerSection
        selectedId={selectedId}
        onOpen={onOpen}
        onClose={() => {}}
        onDecided={() => {}}
        panelSlot={slot}
        headingRef={createRef()}
      />
      <div ref={setSlot} data-testid="slot" />
    </>
  );
}

/** Renders the Section for a person with these roles, loaded first, as the root route does. */
async function renderSection(roles: Role[], options: Options = {}) {
  server.use(getGetMeMockHandler({ displayName: "Megan Carter", roles }));
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  await client.prefetchQuery(meQueryOptions());
  render(
    <QueryClientProvider client={client}>
      <Host {...options} />
    </QueryClientProvider>,
  );
}

const banner = () => screen.findByRole("region", { name: "Waiting for a decision" });

describe("PendingBannerSection", () => {
  it("shows the oldest pending approval, and opens it from Review", async () => {
    const onOpen = vi.fn();
    server.use(
      getApprovalsListMockHandler({
        items: [
          pending(ids.eleven, 11),
          pending(ids.ten, 10),
          pending(ids.nine, 9, "Intake agent"),
        ],
      }),
    );
    await renderSection(["admin"], { onOpen });

    const region = await banner();
    expect(region).toHaveTextContent("Intake agent wants to export Tenant arrears");
    expect(region).toHaveTextContent("Acting for D. Patel.");
    await userEvent.click(within(region).getByRole("button", { name: "Review" }));
    expect(onOpen).toHaveBeenCalledWith(ids.nine);
  });

  it("follows nextCursor, says so when a later page fails, and shows its last row once it loads", async () => {
    let failing = true;
    const title = "Something went wrong on our side.";
    server.use(
      http.get("*/api/v1/approvals", async ({ request }) => {
        if (new URL(request.url).searchParams.get("cursor") !== "c2") {
          return HttpResponse.json({ items: [pending(ids.ten, 10)], nextCursor: "c2" });
        }
        if (failing) {
          return HttpResponse.json({ type: "internal", status: 500, title }, { status: 500 });
        }
        await delay(100);
        return HttpResponse.json({ items: [pending(ids.nine, 9, "Intake agent")] });
      }),
    );
    await renderSection(["admin"]);

    expect(await screen.findByText(title)).toBeInTheDocument();
    failing = false;
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    // While the page is asked again, the error goes, as on a first load.
    expect(screen.queryByText(title)).not.toBeInTheDocument();
    expect(await banner()).toHaveTextContent("Intake agent wants to export Tenant arrears");
  });

  it("shows no banner and no error with none pending", async () => {
    server.use(getApprovalsListMockHandler({ items: [] }));
    await renderSection(["admin"]);

    // While the list loads there's nothing either, so wait for its answer.
    await waitFor(() => expect(answered).toContain("/api/v1/approvals"));
    expect(
      screen.queryByRole("region", { name: "Waiting for a decision" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("opens the panel for an auditor with no note and no Approve or Deny", async () => {
    server.use(getApprovalsListMockHandler({ items: [pending(ids.nine, 9)] }));
    await renderSection(["auditor"], { selectedId: ids.nine });

    const panel = within(screen.getByTestId("slot"));
    expect(
      await panel.findByRole("heading", { name: "Export Tenant arrears" }),
    ).toBeInTheDocument();
    expect(panel.queryByRole("textbox")).not.toBeInTheDocument();
    expect(panel.queryByRole("button", { name: /Approve|Deny/ })).not.toBeInTheDocument();
  });

  it("opens a not-found panel for an id that isn't pending", async () => {
    server.use(getApprovalsListMockHandler({ items: [pending(ids.nine, 9)] }));
    await renderSection(["admin"], { selectedId: ids.ten });

    const panel = within(screen.getByTestId("slot"));
    expect(
      await panel.findByText(/This approval isn't waiting for a decision\./),
    ).toBeInTheDocument();
    expect(panel.getByRole("button", { name: "Close" })).toBeInTheDocument();
  });
});

describe("PendingBannerSection: refresh", () => {
  afterEach(() => vi.useRealTimers());

  // "a new approval": the banner's half. The tile's is in SummaryTilesSection.
  it("shows a new approval within 10 seconds, with no input", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let items: ApprovalSummary[] = [];
    server.use(getApprovalsListMockHandler(() => ({ items })));
    await renderSection(["auditor"]);
    await waitFor(() => expect(answered).toContain("/api/v1/approvals"));

    items = [pending(ids.nine, 9, "Intake agent")];
    await act(() => vi.advanceTimersByTimeAsync(10_000));

    expect(await banner()).toHaveTextContent("Intake agent wants to export Tenant arrears");
  });

  it("keeps the banner, with no error, when a refresh fails", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let failing = false;
    server.use(
      http.get("*/api/v1/approvals", () =>
        failing
          ? HttpResponse.json({ type: "internal", status: 500, title: "Down." }, { status: 500 })
          : HttpResponse.json({ items: [pending(ids.nine, 9, "Intake agent")] }),
      ),
    );
    await renderSection(["auditor"]);
    await banner();

    failing = true;
    answered.length = 0;
    await act(() => vi.advanceTimersByTimeAsync(10_000));
    await waitFor(() => expect(answered).toContain("/api/v1/approvals"));

    expect(await banner()).toHaveTextContent("Intake agent wants to export Tenant arrears");
    expect(screen.queryByText("Down.")).not.toBeInTheDocument();
  });
});

describe("PendingBannerSection: time", () => {
  afterEach(() => vi.useRealTimers());

  // "an expiry counts down", in the banner.
  it("counts the expiry down at the next minute, with no data change", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-11-25T14:00:30Z"));
    server.use(
      getApprovalsListMockHandler({
        items: [{ ...pending(ids.nine, 9), expiresAt: "2026-11-25T14:02:50Z" }],
      }),
    );
    await renderSection(["auditor"]);
    expect(await banner()).toHaveTextContent("Expires in 2 minutes");

    await act(() => vi.advanceTimersByTimeAsync(30_000));

    expect(await banner()).toHaveTextContent("Expires in 1 minute");
  });
});
