import { fireEvent, render, screen, within } from "@testing-library/react";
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

  // A panel opened on pointerdown would lose its focus to the pressed cell
  // (AURO-189), so a pointer opens the row when the press ends.
  it("opens a pressed decision when the press ends, not when it starts", async () => {
    const user = userEvent.setup();
    const onRowAction = vi.fn();
    renderTable({ onRowAction });
    const target = screen.getByText("Repairs triage");

    await user.pointer({ keys: "[MouseLeft>]", target });
    expect(onRowAction).not.toHaveBeenCalled();

    await user.pointer({ keys: "[/MouseLeft]", target });
    expect(onRowAction).toHaveBeenCalledTimes(1);
    expect(onRowAction).toHaveBeenCalledWith("dec-0042");
  });

  it("opens with Enter at once, even after a right press that never ended", async () => {
    const user = userEvent.setup();
    const onRowAction = vi.fn();
    renderTable({ onRowAction });

    await user.pointer({ keys: "[MouseRight>]", target: screen.getByText("Tenancy assistant") });
    await user.keyboard("{ArrowDown}{Enter}");

    expect(onRowAction).toHaveBeenCalledTimes(1);
  });

  // A ctrl+click on a Mac opens the context menu with the primary button, and
  // Safari sends no pointercancel when a native drag starts.
  it.each(["contextmenu", "dragstart"])(
    "ends a press that %s takes over, and opens nothing for it",
    async (takeover) => {
      const user = userEvent.setup();
      const onRowAction = vi.fn();
      renderTable({ onRowAction });

      const pressed = screen.getByText("Tenancy assistant");
      await user.pointer({ keys: "[MouseLeft>]", target: pressed });
      fireEvent(pressed, new Event(takeover, { bubbles: true }));
      // A release that does come later, anywhere on the page, opens nothing.
      await user.pointer({ keys: "[/MouseLeft]", target: document.body });
      expect(onRowAction).not.toHaveBeenCalled();

      await user.keyboard("{ArrowDown}{Enter}");
      expect(onRowAction).toHaveBeenCalledTimes(1);
    },
  );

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

    expect(screen.getByRole("columnheader", { name: "Agent" })).toHaveClass(
      "border-b-2",
      "text-ink-subtle",
      "border-hairline",
    );
    expect(screen.getByRole("columnheader", { name: "Agent" })).not.toHaveClass("bg-surface-2");
    const [firstCell] = within(bodyRows()[0] as HTMLElement).getAllByRole("rowheader");
    expect(firstCell).toHaveClass("border-hairline");
    expect(bodyRows()[0]).toHaveClass(
      "data-hovered:bg-table-hover",
      "data-selected:bg-accent-soft",
    );
  });

  it("marks no row as selectable when rows can't be opened", () => {
    renderTable();

    expect(bodyRows().every((row) => !row.hasAttribute("aria-selected"))).toBe(true);
  });

  // "focus on a cell".
  it("rings the row, not the cell, when a cell has focus, and rings a column header", async () => {
    const user = userEvent.setup();
    renderTable({ onRowAction: () => {} });

    await user.tab();
    await user.keyboard("{ArrowRight}");
    const cell = document.activeElement as HTMLElement;
    expect(cell).toHaveAttribute("role", "rowheader");
    expect(cell.className).not.toContain("ring-");
    expect(cell.className).not.toContain("outline-focus");
    const row = bodyRows()[0];
    expect(row).toHaveAttribute("data-focus-visible-within", "true");
    expect(row).toHaveClass("data-focus-visible-within:outline-focus");
    // The cell's divider sits under the ring's bottom edge, so it takes its colour.
    expect(cell).toHaveClass("group-data-focus-visible-within:border-focus");

    await user.keyboard("{ArrowUp}");
    expect(document.activeElement).toHaveAttribute("role", "columnheader");
    expect(document.activeElement).toHaveClass("data-focus-visible:ring-focus");
  });

  // "an enabled control" and "a read-only table".
  it("shows a pointer on its rows only when they can be opened", () => {
    const { unmount } = renderTable({ onRowAction: () => {} });
    expect(bodyRows().every((row) => row.classList.contains("cursor-pointer"))).toBe(true);
    unmount();

    renderTable();
    expect(bodyRows().some((row) => row.classList.contains("cursor-pointer"))).toBe(false);
  });

  // "a column on one line".
  it("keeps a noWrap column's header and cells on one line, and no other column's", () => {
    renderTable({
      columns: [
        { id: "agent", name: "Agent", isRowHeader: true },
        { id: "result", name: "Result", noWrap: true },
      ],
    });

    expect(screen.getByRole("columnheader", { name: "Result" })).toHaveClass("whitespace-nowrap");
    expect(screen.getByRole("columnheader", { name: "Agent" })).not.toHaveClass(
      "whitespace-nowrap",
    );
    for (const row of bodyRows()) {
      expect(within(row).getByRole("gridcell")).toHaveClass("whitespace-nowrap");
      expect(within(row).getByRole("rowheader")).not.toHaveClass("whitespace-nowrap");
    }
  });

  it("shows the empty state when there are no rows", () => {
    renderTable({ rows: [], emptyState: "No decisions yet" });

    expect(screen.getByText("No decisions yet")).toBeInTheDocument();
  });

  it("draws its own border unless it's flush", () => {
    const { unmount } = renderTable();
    expect(screen.getByRole("grid", { name: "Decisions" }).parentElement).toHaveClass(
      "border",
      "rounded-panel",
      "min-h-100",
    );
    unmount();

    renderTable({ variant: "flush" });
    const box = screen.getByRole("grid", { name: "Decisions" }).parentElement;
    expect(box).not.toHaveClass("border");
    expect(box).toHaveClass("min-h-100");
  });

  it("adds a layout className", () => {
    renderTable({ className: "mt-4" });

    expect(screen.getByRole("grid", { name: "Decisions" }).parentElement).toHaveClass(
      "w-full",
      "mt-4",
    );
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
