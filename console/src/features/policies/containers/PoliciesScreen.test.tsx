import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import {
  getPoliciesGetResponseMock,
  getPoliciesListResponseMock,
} from "../../../shared/api/mocks/index.msw";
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
  http.get("*/api/v1/policies/:key", ({ params }) =>
    HttpResponse.json({
      ...getPoliciesGetResponseMock(),
      key: params.key,
      rules: [
        {
          id: "r1",
          key: "card.no-card-data",
          description: "Card data never reaches a model.",
          effect: "deny",
          activePolicyCount: 1,
        },
      ],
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

  it("shows every library policy as a card, added or not, with one to build your own", async () => {
    renderScreen({ tab: "library" });

    const cards = within(await screen.findByRole("list", { name: "Auro library" }));
    expect(cards.getAllByRole("heading").map((heading) => heading.textContent)).toEqual([
      "Privacy Act starter",
      "Card data",
      "Build your own",
    ]);
    expect(cards.getAllByText("Added")).toHaveLength(1);
    // The rules come from each policy's own request.
    await waitFor(() =>
      expect(cards.getAllByText("Card data never reaches a model.")).toHaveLength(2),
    );
    expect(screen.queryByRole("button", { name: /^Not added/ })).not.toBeInTheDocument();
  });

  it("searches the library by name, and says when nothing matches", async () => {
    renderScreen({ tab: "library", q: "card" });
    const cards = within(await screen.findByRole("list", { name: "Auro library" }));
    expect(cards.getAllByRole("heading").map((heading) => heading.textContent)).toEqual([
      "Card data",
    ]);

    cleanup();
    renderScreen({ tab: "library", q: "zebra" });
    expect(await screen.findByText("Nothing matches that name")).toBeInTheDocument();
  });

  it("clears the filters when the tab changes", async () => {
    const { onFilter, user } = renderScreen({ source: "own", q: "card" });

    await user.click(screen.getByRole("button", { name: "Auro library" }));

    expect(onFilter).toHaveBeenCalledWith({ tab: "library" });
  });
});
