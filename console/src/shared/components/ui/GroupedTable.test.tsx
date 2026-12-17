import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { GroupedTable, type GroupedTableGroup } from "./GroupedTable";

const columns = [
  { id: "name", name: "Name", isRowHeader: true },
  { id: "type", name: "Type" },
  { id: "tools", name: "Tools" },
];

const agents: GroupedTableGroup = {
  id: "agents",
  heading: "Agents",
  rows: [{ id: "a1", cells: { name: "Intake assistant", type: "Agent", tools: null } }],
};

const servers: GroupedTableGroup = {
  id: "servers",
  heading: "MCP servers",
  rows: [{ id: "s1", cells: { name: "Case system", type: "MCP server", tools: 3 } }],
};

function table(groups: GroupedTableGroup[]) {
  return <GroupedTable aria-label="Agents and MCP servers" columns={columns} groups={groups} />;
}

function bodyRows() {
  const body = screen.getAllByRole("rowgroup")[1];
  if (!body) throw new Error("the table has no body");
  return within(body).getAllByRole("row");
}

function cellTexts(row: HTMLElement) {
  return Array.from(row.querySelectorAll("td, th"), (cell) => cell.textContent);
}

describe("GroupedTable", () => {
  it("shows the columns, then each group's heading row and its rows, in order", () => {
    render(table([agents, servers]));

    const grid = screen.getByRole("grid", { name: "Agents and MCP servers" });
    expect(
      within(grid)
        .getAllByRole("columnheader")
        .map((column) => column.textContent),
    ).toEqual(["Name", "Type", "Tools"]);
    expect(bodyRows().map(cellTexts)).toEqual([
      ["Agents"],
      ["Intake assistant", "Agent", ""],
      ["MCP servers"],
      ["Case system", "MCP server", "3"],
    ]);
  });

  it("spans a group's heading and state rows across the columns", () => {
    render(table([{ ...agents, state: "Nothing registered yet." }, servers]));

    const [heading, state] = bodyRows();
    if (!heading || !state) throw new Error("missing rows");
    expect(within(heading).getByText("Agents").closest("td")).toHaveAttribute("colspan", "3");
    expect(within(state).getByText("Nothing registered yet.").closest("td")).toHaveAttribute(
      "colspan",
      "3",
    );
  });

  it("shows a group's state in place of its rows, and leaves the other group's rows", () => {
    render(table([{ ...agents, state: "This list isn't served yet." }, servers]));

    expect(bodyRows().map(cellTexts)).toEqual([
      ["Agents"],
      ["This list isn't served yet."],
      ["MCP servers"],
      ["Case system", "MCP server", "3"],
    ]);
    expect(screen.queryByText("Intake assistant")).not.toBeInTheDocument();
  });

  it("ends a group with more pages in its own Load more row, with the last failure's title", async () => {
    const onLoadMore = vi.fn();
    render(
      table([
        {
          ...agents,
          loadMore: { isLoading: false, onLoadMore, error: "The list is unavailable." },
        },
        servers,
      ]),
    );

    const more = bodyRows()[2];
    if (!more) throw new Error("no Load more row");
    expect(within(more).getByRole("alert")).toHaveTextContent("The list is unavailable.");
    expect(within(more).getByRole("alert")).toHaveClass("text-danger-text");
    await userEvent.click(within(more).getByRole("button", { name: "Load more" }));
    expect(onLoadMore).toHaveBeenCalledTimes(1);
    expect(bodyRows()[3]).toHaveTextContent("MCP servers");
  });

  it("shows Load more pending while it loads", () => {
    render(table([{ ...agents, loadMore: { isLoading: true, onLoadMore: () => {} } }]));
    const button = screen.getByRole("button", { name: "Load more" });

    expect(button).toHaveAttribute("data-pending");
    expect(within(button).getByRole("progressbar")).toBeInTheDocument();
  });

  it("moves focus to the first new row of the group that loaded more, when the parent renders again", async () => {
    const loadMore = { isLoading: false, onLoadMore: () => {} };
    const { rerender } = render(table([{ ...agents, loadMore }, servers]));
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    const more = {
      ...agents,
      rows: [
        ...agents.rows,
        { id: "a2", cells: { name: "Repairs triage", type: "Agent", tools: null } },
      ],
    };
    // The groups are new arrays on each render, as a View builds them inline.
    rerender(table([{ ...more }, { ...servers }]));
    rerender(table([{ ...more }, { ...servers }]));

    await waitFor(() =>
      expect(screen.getByText("Repairs triage").closest('[role="row"]')).toHaveFocus(),
    );
  });

  it("keeps two groups' rows apart when they share an id", () => {
    render(
      table([
        agents,
        { ...servers, rows: [{ id: "a1", cells: { name: "Case system", type: "MCP server" } }] },
      ]),
    );

    expect(screen.getByText("Intake assistant")).toBeInTheDocument();
    expect(screen.getByText("Case system")).toBeInTheDocument();
  });
});
