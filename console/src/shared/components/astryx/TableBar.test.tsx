import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { TableBar } from "./TableBar";

const search = { label: "Search by name", value: "", onChange: () => {} };

describe("TableBar", () => {
  it("puts the search first, and the dates, export and main button last", () => {
    render(
      <TableBar
        search={search}
        filters={<button type="button">Type</button>}
        dates={<button type="button">Last 30 days</button>}
        exportAs={{ isDisabled: false, items: [] }}
        action={<button type="button">Create New</button>}
      />,
    );
    const names = [...document.querySelectorAll("input, button")]
      .map((control) => control.getAttribute("aria-label") ?? control.textContent)
      .filter(Boolean);
    expect(names.slice(-4)).toEqual(["Type", "Last 30 days", "Export", "Create New"]);
    expect(document.querySelector("input, button")).toBe(
      screen.getByRole("searchbox", { name: "Search by name" }),
    );
  });

  it("opens the export's formats from an icon button", async () => {
    const onClick = vi.fn();
    render(
      <TableBar
        search={search}
        exportAs={{ isDisabled: false, items: [{ label: "CSV file", onClick }] }}
      />,
    );
    await userEvent.click(screen.getByRole("button", { name: "Export" }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "CSV file" }));
    expect(onClick).toHaveBeenCalledOnce();
  });

  it("has no export for a table that can't be saved", () => {
    render(<TableBar search={search} />);
    expect(screen.queryByRole("button", { name: "Export" })).not.toBeInTheDocument();
  });
});
