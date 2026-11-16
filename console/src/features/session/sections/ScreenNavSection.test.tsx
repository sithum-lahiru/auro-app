import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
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

function renderSection(roles: Role[]) {
  server.use(getGetMeMockHandler({ displayName: "Jordan Blake", roles }));
  const client = createQueryClient();
  render(
    <QueryClientProvider client={client}>
      <ScreenNavSection currentPath="/decisions" />
    </QueryClientProvider>,
  );
  return client;
}

async function linksFor(roles: Role[]) {
  renderSection(roles);
  const nav = await screen.findByRole("navigation", { name: "Screens" });
  return Array.from(nav.querySelectorAll("a"), (link) => link.textContent);
}

describe("ScreenNavSection", () => {
  it.each<Role>(["admin", "auditor"])("links all three screens for %s", async (role) => {
    expect(await linksFor([role])).toEqual(["Decisions", "Approvals", "Evidence"]);
  });

  it("links only Approvals for an approver", async () => {
    expect(await linksFor(["approver"])).toEqual(["Approvals"]);
  });

  it("renders no navigation for a person with no role", async () => {
    const client = renderSection([]);

    await waitFor(() => expect(client.getQueryState(getGetMeQueryKey())?.status).toBe("success"));
    expect(screen.queryByRole("navigation", { name: "Screens" })).not.toBeInTheDocument();
  });
});
