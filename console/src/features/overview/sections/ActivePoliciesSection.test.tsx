import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getGetSummaryResponseMock,
  getPoliciesListMockHandler,
  getPoliciesListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import type { PolicySummary } from "../services/overview-types";
import { ActivePoliciesSection } from "./ActivePoliciesSection";

let statuses: string[][] = [];
const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  statuses = [];
});
afterAll(() => server.close());

function renderSection() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <ActivePoliciesSection />
    </QueryClientProvider>,
  );
}

/** A mock policy with these fields, as a one-item list. */
const policy = (fields: Partial<PolicySummary>) =>
  getPoliciesListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, ...fields }));

const policies = {
  items: [
    ...policy({
      id: "p1",
      name: "Privacy Act starter",
      origin: "auro_default" as const,
      version: "14",
      ruleCount: 12,
    }),
    ...policy({
      id: "p2",
      name: "Northwind records",
      origin: "custom" as const,
      version: undefined,
      ruleCount: 1,
    }),
  ],
};

function summaryWith(activeAuroDefault: number, activeCustom: number) {
  const body = getGetSummaryResponseMock();
  return { ...body, policies: { ...body.policies, activeAuroDefault, activeCustom } };
}

describe("ActivePoliciesSection", () => {
  it("lists the active policies with origin, version and rule count, and the count beside the title", async () => {
    server.use(
      getPoliciesListMockHandler(({ request }) => {
        statuses.push(new URL(request.url).searchParams.getAll("status"));
        return policies;
      }),
      http.get("*/api/v1/summary", () => HttpResponse.json(summaryWith(4, 1))),
    );
    renderSection();

    expect(await screen.findByText("Auro default · v14 · 12 rules")).toBeInTheDocument();
    expect(screen.getByText("Custom · 1 rule")).toBeInTheDocument();
    expect(await screen.findByText("5 active")).toBeInTheDocument();
    expect(statuses).toEqual([["active"]]);
  });

  it("says there are more when the first page has a next cursor", async () => {
    server.use(
      getPoliciesListMockHandler({ ...policies, nextCursor: "c2" }),
      http.get("*/api/v1/summary", () => HttpResponse.json(summaryWith(60, 0))),
    );
    renderSection();

    expect(
      await screen.findByText("More policies are active than are shown here."),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("says none is active when the list is empty", async () => {
    server.use(
      getPoliciesListMockHandler({ items: [] }),
      http.get("*/api/v1/summary", () => HttpResponse.json(summaryWith(0, 0))),
    );
    renderSection();

    expect(await screen.findByText("No policy is active.")).toBeInTheDocument();
    expect(screen.queryByText(/shown here/)).not.toBeInTheDocument();
  });

  it("leaves the count out when the summary fails, and still lists the policies", async () => {
    let answered = false;
    server.use(
      getPoliciesListMockHandler(policies),
      http.get("*/api/v1/summary", () => {
        answered = true;
        return HttpResponse.json(
          { type: "internal", status: 500, title: "Something went wrong on our side." },
          { status: 500 },
        );
      }),
    );
    renderSection();

    expect(await screen.findByText("Privacy Act starter")).toBeInTheDocument();
    await waitFor(() => expect(answered).toBe(true));
    expect(screen.queryByText(/active$/)).not.toBeInTheDocument();
  });
});
