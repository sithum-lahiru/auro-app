import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getApprovalsListMockHandler,
  getApprovalsListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import type { ApprovalStatus } from "../services/approval-types";
import { ApprovalInboxSection } from "./ApprovalInboxSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection(status?: ApprovalStatus, client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <ApprovalInboxSection status={status} />
    </QueryClientProvider>,
  );
}

function page(displayName: string, nextCursor?: string) {
  const items = getApprovalsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, onBehalfOf: undefined, actor: { ...item.actor, displayName } }));
  return { items, nextCursor };
}

function problem(type: string, status: number, title: string) {
  return http.get("*/api/v1/approvals", () =>
    HttpResponse.json({ type, status, title }, { status }),
  );
}

// The console retries a 5xx with backoff; these tests want only the final state.
function noRetry() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  return client;
}

describe("ApprovalInboxSection", () => {
  it.each([
    [undefined, "pending"],
    ["approved", "approved"],
  ] as const)("asks the API for status %s as %s", async (status, asked) => {
    const statuses: (string | null)[] = [];
    server.use(
      getApprovalsListMockHandler(({ request }) => {
        statuses.push(new URL(request.url).searchParams.get("status"));
        return page("Intake assistant");
      }),
    );
    renderSection(status);

    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();
    expect(statuses).toEqual([asked]);
  });

  it("appends the next page below the first on Load more", async () => {
    server.use(
      getApprovalsListMockHandler(({ request }) =>
        new URL(request.url).searchParams.get("cursor") === "c2"
          ? page("Second page actor")
          : page("First page actor", "c2"),
      ),
    );
    renderSection();

    expect(await screen.findByText("First page actor")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByText("Second page actor")).toBeInTheDocument();
    expect(screen.getByText("First page actor")).toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no table", async () => {
    server.use(
      problem("no-role", 403, "The approvals list needs the admin, approver or auditor role."),
    );
    renderSection();

    expect(
      await screen.findByText("The approvals list needs the admin, approver or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("shows the error state with the Problem's title and a retry, and no status code", async () => {
    server.use(problem("internal", 500, "Something went wrong on our side."));
    renderSection(undefined, noRetry());

    expect(await screen.findByText("Something went wrong on our side.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByText(/500/)).not.toBeInTheDocument();
  });

  it("says nothing is waiting when the inbox is empty", async () => {
    server.use(getApprovalsListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No pending approvals")).toBeInTheDocument();
  });

  it("names the status when a filtered list is empty", async () => {
    server.use(getApprovalsListMockHandler({ items: [] }));
    renderSection("denied");

    expect(await screen.findByText("No denied approvals")).toBeInTheDocument();
  });
});
