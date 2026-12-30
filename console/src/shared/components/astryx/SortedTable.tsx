import {
  Table,
  type TableColumn,
  type TableProps,
  type TableSortState,
  useTableSortable,
  useTableStickyColumns,
} from "@astryxdesign/core/Table";
import { useState } from "react";
import { type SortDirection, type SortValue, sortRows } from "../../utils/sort-rows";
import { rowClick } from "./row-click";

export type SortedColumn<T extends Record<string, unknown>> = Omit<TableColumn<T>, "sortable"> & {
  /** What its heading sorts by. */
  sortBy?: (row: T) => SortValue;
};

export type SortedTableProps<T extends Record<string, unknown>> = Omit<
  TableProps<T>,
  // A row that opens lights up under the mouse, and no other row does.
  "data" | "columns" | "hasHover"
> & {
  data: T[];
  columns: SortedColumn<T>[];
  /**
   * The buttons on each row. They come first, after any tick boxes, and both
   * stay in view when the table scrolls sideways.
   */
  actions?: Omit<TableColumn<T>, "key" | "sortable">;
  /** The order it opens in. Without one it opens in the order of `data`, with no chevron lit. */
  defaultSort?: { key: string; direction: SortDirection };
  /** How many rows show. The rest still count when it sorts. */
  limit?: number;
};

const actionsKey = "actions";

/**
 * The console's table of records. Every heading sorts by its column, with the same
 * chevrons. A row whose name opens something opens from anywhere on it.
 */
export function SortedTable<T extends Record<string, unknown>>({
  data,
  columns,
  actions,
  defaultSort,
  limit,
  plugins,
  ...table
}: SortedTableProps<T>) {
  const [chosen, setChosen] = useState<TableSortState>();
  const opening: TableSortState = defaultSort
    ? [{ sortKey: defaultSort.key, direction: defaultSort.direction }]
    : [];
  // Another tab may not have the column that was chosen on this one.
  const isHere = chosen?.every(({ sortKey }) => columns.some(({ key }) => key === sortKey));
  const sort = chosen && isHere ? chosen : opening;
  const sortable = useTableSortable<T>({
    sort,
    onSortChange: setChosen,
    allowUnsortedState: !defaultSort,
  });
  // Pins every column up to this one, so the tick boxes too.
  const pinned = useTableStickyColumns<T>({ startKeys: actions ? [actionsKey] : [] });
  const [by] = sort;
  const sortBy = columns.find(({ key }) => key === by?.sortKey)?.sortBy;
  const rows = by && sortBy ? sortRows(data, sortBy, by.direction) : data;
  return (
    <Table<T>
      {...table}
      data={rows.slice(0, limit)}
      columns={[
        ...(actions ? [{ ...actions, key: actionsKey }] : []),
        ...columns.map(({ sortBy, ...column }) => ({ ...column, sortable: Boolean(sortBy) })),
      ]}
      plugins={{ sortable, ...plugins, pinned, rowClick }}
    />
  );
}
