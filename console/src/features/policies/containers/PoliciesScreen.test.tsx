import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { getPoliciesListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import type { PoliciesSearch } from "../utils/search-params";
import { PoliciesScreen } from "./PoliciesScreen";

const [base] = getPoliciesListResponseMock().items;
if (!base) throw new Error("the mock has no items");

const server = setupServer(
  http.get("*/api/v1/policies", () =>
    HttpResponse.json({
      items: [
        { ...base, id: "p1", key: "starter", name: "Privacy Act starter", status: "active" },
        { ...base, id: "p2", key: "card", name: "Card data", status: "not_applied" },
      ].map((policy) => ({ ...policy, origin: "auro_default" })),
    }),
  ),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

function renderScreen(search: PoliciesSearch) {
  const onFilter = vi.fn();
  render(
    <QueryClientProvider client={createQueryClient()}>
      <PoliciesScreen search={search} onFilter={onFilter} onOpen={() => {}} />
    </QueryClientProvider>,
  );
  return { onFilter, user: userEvent.setup() };
}

describe("PoliciesScreen", () => {
  it("opens on the client's policies, on and off", async () => {
    renderScreen({});

    expect(await screen.findByRole("table", { name: "Policies" })).toBeInTheDocument();
    expect(screen.getByText("Privacy Act starter")).toBeInTheDocument();
    expect(screen.getByText("Card data")).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Status" })).not.toBeInTheDocument();
  });

  it("shows the library's policies that aren't added on its own tab", async () => {
    renderScreen({ tab: "library" });

    expect(await screen.findByRole("table", { name: "Auro library" })).toBeInTheDocument();
    expect(screen.getByText("Card data")).toBeInTheDocument();
    expect(screen.queryByText("Privacy Act starter")).not.toBeInTheDocument();
  });

  it("clears the filters when the tab changes", async () => {
    const { onFilter, user } = renderScreen({ source: "own", q: "card" });

    await user.click(screen.getByRole("button", { name: "Auro library" }));

    expect(onFilter).toHaveBeenCalledWith({ tab: "library" });
  });

  it("keeps the search text when the library's status changes", async () => {
    const { onFilter, user } = renderScreen({ tab: "library", q: "card" });

    await user.click(await screen.findByRole("button", { name: /^Added/ }));

    expect(onFilter).toHaveBeenCalledWith({ tab: "library", q: "card", library: "added" });
  });
});
