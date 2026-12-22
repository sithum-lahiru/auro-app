import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getGetMeQueryKey } from "../../../shared/api/client";
import { getGetMeMockHandler } from "../../../shared/api/mocks/index.msw";
import type { Role } from "../../../shared/api/model";
import { createQueryClient } from "../../../shared/services/query-client";
import { ScreenNavSection } from "./ScreenNavSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection(roles: Role[], waiting?: number) {
  server.use(getGetMeMockHandler({ displayName: "Jordan Blake", roles }));
  const client = createQueryClient();
  render(
    <QueryClientProvider client={client}>
      <ScreenNavSection currentPath="/decisions" waiting={waiting} />
    </QueryClientProvider>,
  );
  return client;
}

async function linksFor(roles: Role[]) {
  renderSection(roles);
  const nav = await screen.findByRole("navigation", { name: "Primary" });
  return within(nav)
    .getAllByRole("link")
    .map((link) => link.textContent);
}

describe("ScreenNavSection", () => {
  it.each<Role>(["admin", "auditor"])("links all six screens for %s", async (role) => {
    expect(await linksFor([role])).toEqual([
      "Overview",
      "Access control",
      "Audit trail",
      "Policies",
      "Inventory",
      "Evidence",
    ]);
  });

  it("shows an approver only Access control", async () => {
    expect(await linksFor(["approver"])).toEqual(["Access control"]);
  });

  it("shows the count it's given beside Access control", async () => {
    renderSection(["admin"], 3);
    expect(
      await screen.findByRole("link", { name: "Access control, 3 waiting for you" }),
    ).toBeInTheDocument();
  });

  it("renders no navigation for a person with no role", async () => {
    const client = renderSection([]);

    await waitFor(() => expect(client.getQueryState(getGetMeQueryKey())?.status).toBe("success"));
    expect(screen.queryByRole("navigation", { name: "Primary" })).not.toBeInTheDocument();
  });
});
