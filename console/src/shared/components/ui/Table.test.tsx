import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Table } from "./Table";

type Decision = { id: string; agent: string; result: string };

const decisions: Decision[] = [
  { id: "dec-0041", agent: "Tenancy assistant", result: "Allowed" },
  { id: "dec-0042", agent: "Repairs triage", result: "Blocked" },
  { id: "dec-0043", agent: "Rent arrears helper", result: "Needs approval" },
];

const columns = [
  { id: "agent", name: "Agent", isRowHeader: true },
  { id: "result", name: "Result" },
];

function renderTable(props: Partial<Parameters<typeof Table<Decision>>[0]> = {}) {
  return render(
    <Table<Decision>
      aria-label="Decisions"
      columns={columns}
      rows={decisions}
      rowKey={(row) => row.id}
      renderCell={(row, columnId) => (columnId === "agent" ? row.agent : row.result)}
      {...props}
    />,
  );
}

function bodyRows() {
  const body = screen.getAllByRole("rowgroup")[1];
  if (!body) throw new Error("the table has no body");
  return within(body).getAllByRole("row");
}

describe("Table", () => {
  it("opens the second decision with Down and Enter", async () => {
    const user = userEvent.setup();
    const onRowAction = vi.fn();
    renderTable({ onRowAction });

    await user.tab();
    await user.keyboard("{ArrowDown}{Enter}");

    expect(onRowAction).toHaveBeenCalledTimes(1);
    expect(onRowAction).toHaveBeenCalledWith("dec-0042");
  });

  it("opens a decision with a click", async () => {
    const user = userEvent.setup();
    const onRowAction = vi.fn();
    renderTable({ onRowAction });

    await user.click(screen.getByText("Rent arrears helper"));

    expect(onRowAction).toHaveBeenCalledTimes(1);
    expect(onRowAction).toHaveBeenCalledWith("dec-0043");
  });

  it("opens another decision with a click while one is open", async () => {
    const user = userEvent.setup();
    const onRowAction = vi.fn();
    renderTable({ selectedKey: "dec-0041", onRowAction });

    await user.click(screen.getByText("Rent arrears helper"));

    expect(onRowAction).toHaveBeenCalledWith("dec-0043");
  });

  it("opens another decision with Down and Enter while one is open", async () => {
    const user = userEvent.setup();
    const onRowAction = vi.fn();
    renderTable({ selectedKey: "dec-0041", onRowAction });

    await user.tab();
    await user.keyboard("{ArrowDown}{Enter}");

    expect(onRowAction).toHaveBeenCalledTimes(1);
    expect(onRowAction).toHaveBeenCalledWith("dec-0042");
  });

  it("shows the row from selectedKey as selected, and no other", () => {
    renderTable({ selectedKey: "dec-0042", onRowAction: () => {} });

    expect(bodyRows().map((row) => row.getAttribute("aria-selected"))).toEqual([
      "false",
      "true",
      "false",
    ]);
    const [openCell] = within(bodyRows()[1] as HTMLElement).getAllByRole("rowheader");
    expect(openCell).toHaveClass(
      "first:group-data-selected:shadow-[inset_4px_0_0_var(--color-accent)]",
    );
  });

  it("follows the table recipe: a plain head, hairline rows, tinted hover and selection", () => {
    renderTable({ onRowAction: () => {} });

    expect(screen.getByRole("columnheader", { name: "Agent" })).toHaveClass("border-hairline");
    expect(screen.getByRole("columnheader", { name: "Agent" })).not.toHaveClass("bg-surface-2");
    const [firstCell] = within(bodyRows()[0] as HTMLElement).getAllByRole("rowheader");
    expect(firstCell).toHaveClass("border-hairline");
    expect(bodyRows()[0]).toHaveClass("data-hovered:bg-row-hover", "data-selected:bg-accent-soft");
  });

  it("marks no row as selectable when rows can't be opened", () => {
    renderTable();

    expect(bodyRows().every((row) => !row.hasAttribute("aria-selected"))).toBe(true);
  });

  it("rings a focused cell and column header like a row", async () => {
    const user = userEvent.setup();
    renderTable({ onRowAction: () => {} });

    await user.tab();
    await user.keyboard("{ArrowRight}");
    expect(document.activeElement).toHaveAttribute("data-focus-visible", "true");
    expect(document.activeElement).toHaveClass("data-focus-visible:ring-focus");

    await user.keyboard("{ArrowUp}");
    expect(document.activeElement).toHaveAttribute("role", "columnheader");
    expect(document.activeElement).toHaveClass("data-focus-visible:ring-focus");
  });

  it("shows the empty state when there are no rows", () => {
    renderTable({ rows: [], emptyState: "No decisions yet" });

    expect(screen.getByText("No decisions yet")).toBeInTheDocument();
  });

  it("draws its own border unless it's flush", () => {
    const { unmount } = renderTable();
    expect(screen.getByRole("grid", { name: "Decisions" })).toHaveClass("border", "rounded-panel");
    unmount();

    renderTable({ variant: "flush" });
    expect(screen.getByRole("grid", { name: "Decisions" })).not.toHaveClass("border");
  });

  it("adds a layout className", () => {
    renderTable({ className: "mt-4" });

    expect(screen.getByRole("grid", { name: "Decisions" })).toHaveClass("w-full", "mt-4");
  });

  it("takes no style prop", () => {
    render(
      <Table<Decision>
        aria-label="Decisions"
        columns={columns}
        rows={decisions}
        rowKey={(row) => row.id}
        renderCell={(row) => row.agent}
        // @ts-expect-error style is banned (ADR-016)
        style={{ color: "red" }}
      />,
    );
  });
});
