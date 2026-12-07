import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getDecisionsGetMockHandler,
  getDecisionsGetResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { DecisionDetailSection } from "./DecisionDetailSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const id = "0b7e6f3a-2c1d-4e5f-8a9b-1c2d3e4f5a6b";

function renderSection(client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <DecisionDetailSection id={id} onClose={() => {}} />
    </QueryClientProvider>,
  );
}

describe("DecisionDetailSection", () => {
  it("shows the pending approval in context", async () => {
    server.use(
      getDecisionsGetMockHandler(
        getDecisionsGetResponseMock({
          id,
          kind: "decision",
          result: "pending",
          history: [],
          approval: {
            id: "ap1",
            status: "pending",
            requestedAt: "2026-11-10T09:00:00Z",
            expiresAt: "2026-11-10T10:00:00Z",
            actor: { id: "a1", type: "agent" },
            action: "invoke",
            canDecide: false,
          },
        }),
      ),
    );
    renderSection();

    expect(await screen.findByText("Needs approval")).toBeInTheDocument();
    expect(screen.getByText("Sent for approval")).toBeInTheDocument();
  });

  it("titles the panel with the id's last eight characters, so two made together differ", async () => {
    server.use(getDecisionsGetMockHandler(getDecisionsGetResponseMock({ id, history: [] })));
    renderSection();

    expect(await screen.findByRole("heading", { name: "Decision 3e4f·5a6b" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Decision 3e4f·5a6b" })).toBeInTheDocument();
  });

  it("shows a decision that isn't there as not found, with no retry", async () => {
    server.use(
      http.get("*/api/v1/decisions/:id", () =>
        HttpResponse.json(
          { type: "not-found", status: 404, title: "There is no decision with that ID." },
          { status: 404 },
        ),
      ),
    );
    renderSection();

    expect(await screen.findByText("There is no decision with that ID.")).toBeInTheDocument();
    expect(screen.getByText(/another environment/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("keeps a loaded decision when a refresh fails", async () => {
    server.use(
      getDecisionsGetMockHandler(
        getDecisionsGetResponseMock({
          id,
          kind: "decision",
          result: "deny",
          reason: "nw-reason-loaded",
          history: [],
        }),
      ),
    );
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    renderSection(client);
    expect(await screen.findByText("nw-reason-loaded")).toBeInTheDocument();

    server.use(
      http.get("*/api/v1/decisions/:id", () =>
        HttpResponse.json(
          {
            type: "unavailable",
            status: 503,
            title: "Auro can't reach its database. Try again in a minute.",
          },
          { status: 503 },
        ),
      ),
    );
    await client.refetchQueries();

    await waitFor(() => expect(client.getQueryCache().getAll()[0]?.state.status).toBe("error"));
    expect(screen.getByText("nw-reason-loaded")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });
});
