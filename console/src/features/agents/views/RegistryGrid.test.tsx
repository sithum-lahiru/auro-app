import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { AgentSummary, McpServerSummary } from "../services/agent-types";
import { RegistryGrid } from "./RegistryGrid";

const agent = (fields: Partial<AgentSummary>): AgentSummary => ({
  id: crypto.randomUUID(),
  type: "agent",
  source: "declared",
  ...fields,
});

const server = (fields: Partial<McpServerSummary>): McpServerSummary => ({
  id: crypto.randomUUID(),
  source: "declared",
  toolCount: 0,
  ...fields,
});

const noServers = { rows: [] };

function bodyRows() {
  const body = screen.getAllByRole("rowgroup")[1];
  if (!body) throw new Error("the grid has no body");
  return within(body)
    .getAllByRole("row")
    .map((row) => Array.from(row.querySelectorAll("td, th"), (cell) => cell.textContent));
}

describe("RegistryGrid", () => {
  // "the agents"
  it("shows the columns, and each agent's name, type, owner and no tools", () => {
    render(
      <RegistryGrid
        agents={{
          rows: [
            agent({
              displayName: "Intake assistant",
              owner: { id: crypto.randomUUID(), type: "app", displayName: "Northwind intake team" },
            }),
            agent({ type: "vendor_agent", key: "applicant-helper" }),
          ],
        }}
        servers={noServers}
      />,
    );

    const grid = screen.getByRole("grid", { name: "Agents and MCP servers" });
    expect(
      within(grid)
        .getAllByRole("columnheader")
        .map((column) => column.textContent),
    ).toEqual(["Name", "Type", "Owner", "Tools"]);
    expect(bodyRows()).toEqual([
      ["Agents"],
      ["Intake assistant", "Agent", "Northwind intake team", ""],
      ["applicant-helper", "Vendor agent", "No owner", ""],
      ["MCP servers"],
    ]);
  });

  // "How the registry names its entries"
  it("names an agent by its display name, then key, then external id, then Unnamed agent", () => {
    render(
      <RegistryGrid
        agents={{
          rows: [
            agent({ displayName: "Intake assistant", key: "intake" }),
            agent({ key: "intake-v2", externalId: "client-1" }),
            agent({ externalId: "finance-faq-bot" }),
            agent({}),
          ],
        }}
        servers={noServers}
      />,
    );

    expect(bodyRows().map((row) => row[0])).toEqual([
      "Agents",
      "Intake assistant",
      "intake-v2",
      "finance-faq-bot",
      "Unnamed agent",
      "MCP servers",
    ]);
  });

  // The spec: the owner's display name, or "No owner", never its id.
  it("reads No owner for an owner with no display name", () => {
    const owner = { id: crypto.randomUUID(), type: "person" as const };
    render(
      <RegistryGrid
        agents={{ rows: [agent({ displayName: "Intake assistant", owner })] }}
        servers={noServers}
      />,
    );
    expect(bodyRows()[1]).toEqual(["Intake assistant", "Agent", "No owner", ""]);
  });

  it("shows a group's state in place of its rows", () => {
    render(
      <RegistryGrid
        agents={{ rows: [], state: "This list isn't served yet." }}
        servers={{ rows: [server({ displayName: "Case system", toolCount: 3 })] }}
      />,
    );

    expect(bodyRows()).toEqual([
      ["Agents"],
      ["This list isn't served yet."],
      ["MCP servers"],
      ["Case system", "MCP server", "No owner", "3"],
    ]);
  });

  // "the MCP servers"
  it("lists the MCP servers below the agents, with their tool count", () => {
    render(
      <RegistryGrid
        agents={{ rows: [agent({ displayName: "Intake assistant" })] }}
        servers={{ rows: [server({ displayName: "Case system", toolCount: 3 })] }}
      />,
    );

    expect(bodyRows()).toEqual([
      ["Agents"],
      ["Intake assistant", "Agent", "No owner", ""],
      ["MCP servers"],
      ["Case system", "MCP server", "No owner", "3"],
    ]);
  });

  // "names and owners fall back"
  it("names a server by its display name, then key, then Unnamed server, each with No owner", () => {
    render(
      <RegistryGrid
        agents={{ rows: [agent({})] }}
        servers={{ rows: [server({ key: "case-system" }), server({})] }}
      />,
    );

    expect(bodyRows()).toEqual([
      ["Agents"],
      ["Unnamed agent", "Agent", "No owner", ""],
      ["MCP servers"],
      ["case-system", "MCP server", "No owner", "0"],
      ["Unnamed server", "MCP server", "No owner", "0"],
    ]);
  });
});
