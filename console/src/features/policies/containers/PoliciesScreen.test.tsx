import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { getPoliciesListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { PoliciesScreen } from "./PoliciesScreen";

const [base] = getPoliciesListResponseMock().items;
if (!base) throw new Error("the mock has no items");

const server = setupServer(
  http.get("*/api/v1/summary", () =>
    HttpResponse.json(
      { type: "internal", status: 500, title: "Something went wrong." },
      { status: 500 },
    ),
  ),
  http.get("*/api/v1/policies", () =>
    HttpResponse.json({ items: [{ ...base, name: "Privacy Act starter", status: "active" }] }),
  ),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

describe("PoliciesScreen", () => {
  it("renders the table when the tiles fail, with each tile reading —", async () => {
    // No retry, so the summary's first load has failed, not just not answered yet.
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    render(
      <QueryClientProvider client={client}>
        <PoliciesScreen search={{}} onOpen={() => {}} onClose={() => {}} />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Privacy Act starter")).toBeInTheDocument();
    expect(screen.getByText("Rules in use").closest("p")).toHaveTextContent(/^—Rules in use$/);
    expect(screen.getByText("Defaults not applied").closest("p")).toHaveTextContent(
      /^—Defaults not applied$/,
    );
    expect(screen.queryByText("Something went wrong.")).not.toBeInTheDocument();
  });
});
