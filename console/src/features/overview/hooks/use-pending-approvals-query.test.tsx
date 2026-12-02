import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, waitFor } from "@testing-library/react";
import { delay, HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { getApprovalsListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { usePendingApprovalsQuery } from "./use-pending-approvals-query";

// Each approvals request's cursor, null for the first page.
const cursors: (string | null)[] = [];

function page(nextCursor?: string) {
  const items = getApprovalsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, status: "pending" as const }));
  return { items, nextCursor };
}

const server = setupServer(
  http.get("*/api/v1/approvals", async ({ request }) => {
    const cursor = new URL(request.url).searchParams.get("cursor");
    cursors.push(cursor);
    await delay(50);
    return HttpResponse.json(cursor === null ? page("c2") : page());
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  cursors.length = 0;
});
afterAll(() => server.close());

function Reader() {
  usePendingApprovalsQuery();
  return null;
}

describe("usePendingApprovalsQuery", () => {
  // The Overview has two readers, the tiles and the banner.
  it("asks for each page once with two readers", async () => {
    render(
      <QueryClientProvider client={createQueryClient()}>
        <Reader />
        <Reader />
      </QueryClientProvider>,
    );

    await waitFor(() => expect(cursors).toContain("c2"));
    await new Promise((resolve) => setTimeout(resolve, 200));
    expect(cursors).toEqual([null, "c2"]);
  });

  // Above 200 pending: refreshing would ask for every page every 10 seconds.
  it("stops refreshing once it has followed a second page", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    render(
      <QueryClientProvider client={createQueryClient()}>
        <Reader />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(cursors).toEqual([null, "c2"]));

    await act(() => vi.advanceTimersByTimeAsync(60_000));

    expect(cursors).toEqual([null, "c2"]);
    vi.useRealTimers();
  });
});
