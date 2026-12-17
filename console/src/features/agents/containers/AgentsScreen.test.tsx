import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getAgentsListResponseMock,
  getMcpServersListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { AgentsScreen } from "./AgentsScreen";

const [base] = getAgentsListResponseMock().items;
const [serverBase] = getMcpServersListResponseMock().items;
if (!base || !serverBase) throw new Error("the mocks have no items");

let observed: () => Response = () => HttpResponse.json({ items: [] });
const api = setupServer(
  http.get("*/api/v1/agents", ({ request }) =>
    new URL(request.url).searchParams.getAll("source").includes("observed")
      ? observed()
      : HttpResponse.json({ items: [{ ...base, displayName: "Intake assistant" }] }),
  ),
  http.get("*/api/v1/mcp-servers", () =>
    HttpResponse.json({ items: [{ ...serverBase, displayName: "Case system" }] }),
  ),
);
beforeAll(() => api.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  observed = () => HttpResponse.json({ items: [] });
});
afterAll(() => api.close());

function renderScreen() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <AgentsScreen />
    </QueryClientProvider>,
  );
}

describe("AgentsScreen", () => {
  it("shows the heading, the registry grid and the found card, with no Register or Block action", async () => {
    renderScreen();

    expect(
      screen.getByRole("heading", { name: "Agents and MCP servers", level: 1 }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();
    expect(screen.getByRole("grid", { name: "Agents and MCP servers" })).toBeInTheDocument();
    expect(await screen.findByText("Every agent Auro has seen is registered.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /register|block/i })).not.toBeInTheDocument();
  });

  // "the found list fails"
  it("shows the found card's error, and both of the grid's groups still show their rows", async () => {
    observed = () =>
      HttpResponse.json(
        { type: "x", status: 500, title: "Auro couldn't read the registry." },
        { status: 500 },
      );
    renderScreen();

    expect(await screen.findByText("Auro couldn't read the registry.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    const grid = screen.getByRole("grid", { name: "Agents and MCP servers" });
    expect(await within(grid).findByText("Intake assistant")).toBeInTheDocument();
    expect(await within(grid).findByText("Case system")).toBeInTheDocument();
  });
});
