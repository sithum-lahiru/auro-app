import { useTableSelection, useTableSelectionState } from "@astryxdesign/core/Table";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { RowLink } from "./RowLink";
import { type SortedColumn, SortedTable } from "./SortedTable";

type Pack = { id: string; name: string; gaps?: number };

const packs: Pack[] = [
  { id: "1", name: "Older", gaps: 10 },
  { id: "2", name: "Building" },
  { id: "3", name: "Newer", gaps: 2 },
];

const columns: SortedColumn<Pack>[] = [
  { key: "name", header: "Name", sortBy: ({ name }) => name },
  { key: "gaps", header: "Gaps", sortBy: ({ gaps }) => gaps },
];

function Tickable({ onOpen = () => {} }: { onOpen?: () => void }) {
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set());
  const { selectionConfig } = useTableSelectionState({
    data: packs,
    idKey: "id",
    selectedKeys,
    setSelectedKeys,
  });
  const selection = useTableSelection<Pack>(selectionConfig);
  return (
    <SortedTable
      data={packs}
      columns={columns.map((column) =>
        column.key === "name"
          ? { ...column, renderCell: ({ name }: Pack) => <RowLink onOpen={onOpen}>{name}</RowLink> }
          : column,
      )}
      idKey="id"
      actions={{ header: "Download", renderCell: () => "ZIP" }}
      plugins={{ selection }}
    />
  );
}

const names = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("cell")[0]?.textContent);

const heading = (name: string) => screen.getByRole("columnheader", { name: new RegExp(name) });

describe("SortedTable", () => {
  it("opens in the order of its rows, sorts each way, then goes back", async () => {
    const user = userEvent.setup();
    render(<SortedTable data={packs} columns={columns} idKey="id" />);
    expect(names()).toEqual(["Older", "Building", "Newer"]);

    const gaps = screen.getByRole("button", { name: "Gaps" });
    await user.click(gaps);
    expect(names()).toEqual(["Newer", "Older", "Building"]);
    expect(heading("Gaps")).toHaveAttribute("aria-sort", "ascending");
    // One with no count stays last.
    await user.click(gaps);
    expect(names()).toEqual(["Older", "Newer", "Building"]);
    expect(heading("Gaps")).toHaveAttribute("aria-sort", "descending");
    await user.click(gaps);
    expect(names()).toEqual(["Older", "Building", "Newer"]);
  });

  it("puts tick boxes first, then the actions, and pins both", () => {
    render(<Tickable />);
    const [first, second, third] = screen.getAllByRole("columnheader");
    expect(within(first as HTMLElement).getByRole("checkbox")).toBeInTheDocument();
    expect(second).toHaveTextContent("Download");
    expect(within(second as HTMLElement).queryByRole("button")).not.toBeInTheDocument();
    expect(first).toHaveAttribute("data-astryx-table-pinned");
    expect(second).toHaveAttribute("data-astryx-table-pinned");
    expect(third).not.toHaveAttribute("data-astryx-table-pinned");
  });

  it("sorts every row before it cuts the list short", async () => {
    render(
      <SortedTable
        data={packs}
        columns={columns}
        idKey="id"
        limit={2}
        defaultSort={{ key: "name", direction: "descending" }}
      />,
    );
    expect(names()).toEqual(["Older", "Newer"]);
    await userEvent.click(screen.getByRole("button", { name: "Name" }));
    expect(names()).toEqual(["Building", "Newer"]);
  });

  it("goes back to its opening order when the chosen column isn't there", async () => {
    const opening = { key: "name", direction: "ascending" } as const;
    const { rerender } = render(
      <SortedTable data={packs} columns={columns} idKey="id" defaultSort={opening} />,
    );
    await userEvent.click(screen.getByRole("button", { name: "Gaps" }));
    expect(names()).toEqual(["Newer", "Older", "Building"]);
    rerender(
      <SortedTable data={packs} columns={columns.slice(0, 1)} idKey="id" defaultSort={opening} />,
    );
    expect(names()).toEqual(["Building", "Newer", "Older"]);
  });

  it("opens a row from anywhere on it, and leaves its other controls alone", async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    const onDownload = vi.fn();
    render(
      <SortedTable
        data={packs}
        idKey="id"
        actions={{
          header: "Actions",
          renderCell: () => (
            <button type="button" onClick={onDownload}>
              Download
            </button>
          ),
        }}
        columns={[
          {
            key: "name",
            header: "Name",
            // Nothing opens the one that's building.
            renderCell: ({ id, name }) =>
              name === "Building" ? name : <RowLink onOpen={() => onOpen(id)}>{name}</RowLink>,
          },
          { key: "gaps", header: "Gaps" },
        ]}
      />,
    );
    await user.click(screen.getByRole("cell", { name: "10" }));
    expect(onOpen).toHaveBeenCalledExactlyOnceWith("1");
    expect(screen.getByRole("button", { name: "Older" })).toHaveFocus();

    await user.click(screen.getByRole("button", { name: "Newer" }));
    expect(onOpen).toHaveBeenCalledTimes(2);
    expect(onDownload).not.toHaveBeenCalled();

    await user.click(screen.getAllByRole("button", { name: "Download" })[0] as HTMLElement);
    await user.click(screen.getByRole("cell", { name: "Building" }));
    expect(onDownload).toHaveBeenCalledOnce();
    expect(onOpen).toHaveBeenCalledTimes(2);
  });

  it("doesn't open a row for a near miss on its tick box", async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    render(<Tickable onOpen={onOpen} />);
    const [box] = screen.getAllByRole("checkbox").slice(1);
    await user.click(box?.closest("td") as HTMLElement);
    expect(onOpen).not.toHaveBeenCalled();
    await user.click(screen.getByRole("cell", { name: "10" }));
    expect(onOpen).toHaveBeenCalledOnce();
  });
});
