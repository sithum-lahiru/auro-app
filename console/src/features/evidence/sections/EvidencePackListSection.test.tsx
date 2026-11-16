import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getEvidencePacksListMockHandler,
  getEvidencePacksListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { EvidencePackListSection } from "./EvidencePackListSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection(client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <EvidencePackListSection />
    </QueryClientProvider>,
  );
}

function page(packKey: string, nextCursor?: string) {
  const items = getEvidencePacksListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, packKey }));
  return { items, nextCursor };
}

function problem(type: string, status: number, title: string) {
  return http.get("*/api/v1/evidence-packs", () =>
    HttpResponse.json({ type, status, title }, { status }),
  );
}

// The console retries a 5xx with backoff; these tests want only the final state.
function noRetry() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  return client;
}

describe("EvidencePackListSection", () => {
  it("appends the next page below the first on Load more", async () => {
    server.use(
      getEvidencePacksListMockHandler(({ request }) =>
        new URL(request.url).searchParams.get("cursor") === "c2"
          ? page("second-page-pack")
          : page("first-page-pack", "c2"),
      ),
    );
    renderSection();

    expect(await screen.findByText("first-page-pack")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByText("second-page-pack")).toBeInTheDocument();
    expect(screen.getByText("first-page-pack")).toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no table", async () => {
    server.use(problem("no-role", 403, "Evidence packs need the admin or auditor role."));
    renderSection();

    expect(
      await screen.findByText("Evidence packs need the admin or auditor role."),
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

  it("says there are no packs when the list is empty", async () => {
    server.use(getEvidencePacksListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No evidence packs")).toBeInTheDocument();
  });
});
