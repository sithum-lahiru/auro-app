import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { LoadMoreTable } from "./LoadMoreTable";

type Row = { id: string; name: string };

const columns = [{ id: "name", name: "Name", isRowHeader: true }];
const noop = () => {};
const first = [{ id: "r1", name: "First page row" }];
const both = [...first, { id: "r2", name: "Second page row" }];

function table(rows: Row[], hasMore: boolean) {
  return (
    <LoadMoreTable
      aria-label="Rows"
      columns={columns}
      rows={rows}
      rowKey={(row: Row) => row.id}
      renderCell={(row: Row) => row.name}
      hasMore={hasMore}
      isLoadingMore={false}
      onLoadMore={noop}
    />
  );
}

describe("LoadMoreTable", () => {
  it("moves focus to the first new row with an inline rowKey, when the parent renders again", async () => {
    const { rerender } = render(table(first, true));
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    rerender(table(both, false));
    rerender(table(both, false));

    await waitFor(() =>
      expect(screen.getByText("Second page row").closest('[role="row"]')).toHaveFocus(),
    );
  });

  // The text red, as every other error, not the fill red (AURO-191).
  it("shows a failed Load more in the error text colour, above the button", () => {
    render(
      <LoadMoreTable
        aria-label="Rows"
        columns={columns}
        rows={first}
        rowKey={(row: Row) => row.id}
        renderCell={(row: Row) => row.name}
        hasMore
        isLoadingMore={false}
        onLoadMore={noop}
        loadMoreError="The list is unavailable."
      />,
    );

    const error = screen.getByRole("alert");
    expect(error).toHaveTextContent("The list is unavailable.");
    expect(error).toHaveClass("text-danger-text");
    expect(error).not.toHaveClass("text-danger");
    expect(screen.getByRole("button", { name: "Load more" })).toBeInTheDocument();
  });

  // "Load more while loading"
  it("shows Load more pending while it loads", () => {
    render(
      <LoadMoreTable
        aria-label="Rows"
        columns={columns}
        rows={first}
        rowKey={(row: Row) => row.id}
        renderCell={(row: Row) => row.name}
        hasMore
        isLoadingMore
        onLoadMore={noop}
      />,
    );
    const button = screen.getByRole("button", { name: "Load more" });

    expect(button).toHaveAttribute("data-pending");
    expect(within(button).getByRole("progressbar")).toBeInTheDocument();
  });
});
