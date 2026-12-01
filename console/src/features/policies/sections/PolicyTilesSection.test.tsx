import { focusManager, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getGetSummaryResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { PolicyTilesSection } from "./PolicyTilesSection";

const policies = {
  activeAuroDefault: 2,
  activeCustom: 1,
  notApplied: 4,
  rulesInUse: 27,
  rulesShared: 6,
};
const failure = () =>
  HttpResponse.json(
    { type: "internal", status: 500, title: "Something went wrong." },
    { status: 500 },
  );

const server = setupServer(
  http.get("*/api/v1/summary", () => HttpResponse.json(getGetSummaryResponseMock({ policies }))),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  focusManager.setFocused(undefined);
});
afterAll(() => server.close());

function renderSection() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <PolicyTilesSection />
    </QueryClientProvider>,
  );
}

/** A tile, by its label, whether or not a detail follows it after " · ". */
const tile = (label: string) => screen.getByText(new RegExp(`^${label}( · |$)`)).closest("p");

describe("PolicyTilesSection", () => {
  it("shows the summary's policy counts", async () => {
    renderSection();

    await waitFor(() => expect(tile("Defaults not applied")).toHaveTextContent("4"));
    expect(tile("Active")).toHaveTextContent("3Active · 2 Auro defaults, 1 custom");
  });

  it("reads — with no error when the first load fails", async () => {
    let asked = 0;
    server.use(
      http.get("*/api/v1/summary", () => {
        asked += 1;
        return failure();
      }),
    );
    renderSection();

    await waitFor(() => expect(asked).toBeGreaterThan(0));
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(tile("Active")).toHaveTextContent(/^—Active$/);
    expect(tile("Defaults not applied")).toHaveTextContent(/^—Defaults not applied$/);
    expect(screen.queryByText("Something went wrong.")).not.toBeInTheDocument();
  });

  it("keeps the numbers when a refresh fails", async () => {
    renderSection();
    await waitFor(() => expect(tile("Defaults not applied")).toHaveTextContent("4"));

    let failed = false;
    server.use(
      http.get("*/api/v1/summary", () => {
        failed = true;
        return failure();
      }),
    );
    await act(async () => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    await waitFor(() => expect(failed).toBe(true));
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));

    expect(tile("Defaults not applied")).toHaveTextContent("4");
    expect(screen.queryByText("Something went wrong.")).not.toBeInTheDocument();
  });
});
