import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getDecisionsListMockHandler,
  getDecisionsListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { DecisionListSection } from "./DecisionListSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection(client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <DecisionListSection filter={{}} onOpen={() => {}} />
    </QueryClientProvider>,
  );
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

  it("says so when nothing matches", async () => {
    server.use(getDecisionsListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No decisions")).toBeInTheDocument();
    expect(screen.getByText("Nothing in the last 30 days.")).toBeInTheDocument();
  });
});
