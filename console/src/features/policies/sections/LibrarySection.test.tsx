import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import {
  getPoliciesGetResponseMock,
  getPoliciesListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { LibrarySection } from "./LibrarySection";

const [base] = getPoliciesListResponseMock().items;
if (!base) throw new Error("the mock has no items");

let roles: string[];
let status: "active" | "not_applied";
let addStatus: number;
const added: unknown[] = [];
const server = setupServer(
  http.get("*/api/v1/me", () => HttpResponse.json({ displayName: "Megan Carter", roles })),
  http.get("*/api/v1/policies", () =>
    HttpResponse.json({
      items: [{ ...base, key: "card-data", name: "Card data", origin: "auro_default", status }],
    }),
  ),
  http.get("*/api/v1/policies/:key", () => HttpResponse.json(getPoliciesGetResponseMock())),
  http.post("*/api/demo/policies/:key/add", ({ params }) => {
    added.push(params.key);
    if (addStatus === 200) status = "active";
    return new HttpResponse(null, { status: addStatus });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
beforeEach(() => {
  roles = ["admin"];
  status = "not_applied";
  addStatus = 200;
  added.length = 0;
});
afterEach(() => vi.unstubAllEnvs());
afterAll(() => server.close());

function renderSection() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <LibrarySection q="" onSearchChange={() => {}} onOpen={() => {}} />
    </QueryClientProvider>,
  );
  return userEvent.setup();
}

const addButton = () => screen.findByRole("button", { name: "Add Card data" });

describe("LibrarySection", () => {
  it("adds a policy in the demo, keeping focus on the button that says so", async () => {
    vi.stubEnv("VITE_DEMO", "true");
    const user = renderSection();

    await vi.waitFor(async () =>
      expect(await addButton()).not.toHaveAttribute("aria-disabled", "true"),
    );
    await user.click(await addButton());

    expect(await screen.findByRole("button", { name: "Card data is added" })).toHaveFocus();
    expect(added).toEqual(["card-data"]);
  });

  it("says when a policy couldn't be added", async () => {
    vi.stubEnv("VITE_DEMO", "true");
    addStatus = 503;
    const user = renderSection();

    await vi.waitFor(async () =>
      expect(await addButton()).not.toHaveAttribute("aria-disabled", "true"),
    );
    await user.click(await addButton());

    expect(await screen.findByRole("alert")).toHaveTextContent("It couldn't be added. Try again.");
    expect(await addButton()).toBeInTheDocument();
  });

  it("keeps Add off in the product, and for an auditor in the demo", async () => {
    const user = renderSection();
    await user.click(await addButton());
    expect(await addButton()).toHaveAttribute("aria-disabled", "true");

    vi.stubEnv("VITE_DEMO", "true");
    roles = ["auditor"];
    cleanup();
    renderSection();
    await user.click(await addButton());
    expect(await addButton()).toHaveAttribute("aria-disabled", "true");
    expect(added).toEqual([]);
  });
});
