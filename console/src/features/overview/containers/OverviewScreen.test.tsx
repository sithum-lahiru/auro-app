import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getApprovalsListMockHandler,
  getApprovalsListResponseMock,
  getDecisionsListMockHandler,
  getEvidencePacksListMockHandler,
  getGetDeploymentMockHandler,
  getGetSummaryMockHandler,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { OverviewScreen } from "./OverviewScreen";

const server = setupServer(
  getGetDeploymentMockHandler({ organisationName: "Northwind Housing Agency" }),
  getGetSummaryMockHandler(),
  getApprovalsListMockHandler(() => ({
    items: getApprovalsListResponseMock()
      .items.slice(0, 1)
      .map((item) => ({ ...item, status: "pending" as const, action: "export" as const })),
  })),
  getDecisionsListMockHandler({ items: [] }),
  getEvidencePacksListMockHandler({ items: [] }),
  http.get("*/api/v1/policies", () =>
    HttpResponse.json(
      { type: "internal", status: 500, title: "Something went wrong on our side." },
      { status: 500 },
    ),
  ),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe("OverviewScreen", () => {
  it("shows one card's error with the Problem's title, and renders the rest", async () => {
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    render(
      <QueryClientProvider client={client}>
        <OverviewScreen onOpen={() => {}} onClose={() => {}} onDecided={() => {}} />
      </QueryClientProvider>,
    );

    const policies = await screen.findByRole("region", { name: "Active policies" });
    expect(await screen.findByText("Something went wrong on our side.")).toBeInTheDocument();
    expect(policies).toHaveTextContent("Something went wrong on our side.");
    expect(await screen.findByText("AI decisions today")).toBeInTheDocument();
    expect(
      await screen.findByRole("region", { name: "Waiting for a decision" }),
    ).toBeInTheDocument();
    expect(await screen.findByText("No decisions yet.")).toBeInTheDocument();
    expect(await screen.findByText("No evidence pack has been generated yet.")).toBeInTheDocument();
  });
});
