import type { ReactNode } from "react";
import {
  Table as AriaTable,
  Cell,
  Column,
  Row,
  TableBody,
  TableHeader,
} from "react-aria-components";
import { cx } from "./class-names";

export type TableColumn = { id: string; name: string; isRowHeader?: boolean };

/** `framed` draws the table's own border. `flush` draws none, for a table inside a `Card`. */
export type TableVariant = "framed" | "flush";

/**
 * A list of records. The selected row comes from `selectedKey`, which a Page
 * reads from the URL; the table never holds it. Enter or a click calls
 * `onRowAction`, and the Page writes the new key to the URL.
 *
 * Opening a row is a selection, not a React Aria row action: with toggle
 * selection, row actions stop firing once any row is selected. So without
 * `onRowAction` the table has no selection, and `selectedKey` shows nothing.
 */
export type TableProps<T> = {
  "aria-label": string;
  columns: TableColumn[];
  rows: T[];
  rowKey: (row: T) => string;
  renderCell: (row: T, columnId: string) => ReactNode;
  selectedKey?: string | null;
  onRowAction?: (key: string) => void;
  emptyState?: ReactNode;
  variant?: TableVariant;
  className?: string;
};

const variants: Record<TableVariant, string> = {
  framed: "rounded-panel border border-line bg-surface",
  flush: "",
};

export function Table<T>({
  "aria-label": ariaLabel,
  columns,
  rows,
  rowKey,
  renderCell,
  selectedKey,
  onRowAction,
  emptyState,
  variant = "framed",
  className,
}: TableProps<T>) {
  const items = rows.map((row) => ({ id: rowKey(row), row }));
  return (
    <AriaTable
      aria-label={ariaLabel}
      selectionMode={onRowAction ? "single" : "none"}
      selectedKeys={selectedKey ? [selectedKey] : []}
      disallowEmptySelection
      onSelectionChange={(keys) => {
        if (keys === "all") return;
        const [key] = keys;
        if (key !== undefined) onRowAction?.(String(key));
      }}
      className={cx(
        "w-full border-separate border-spacing-0 overflow-hidden text-base",
        variants[variant],
        className,
      )}
    >
      <TableHeader columns={columns}>
        {(column) => (
          <Column
            id={column.id}
            isRowHeader={column.isRowHeader}
            className="border-b border-hairline px-2.5 py-2 text-left text-sm font-medium text-ink-muted outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset"
          >
            {column.name}
          </Column>
        )}
      </TableHeader>
      <TableBody items={items} renderEmptyState={emptyState ? () => emptyState : undefined}>
        {(item) => (
          <Row
            id={item.id}
            columns={columns}
            className="group cursor-default outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset data-hovered:bg-row-hover data-selected:bg-accent-soft"
          >
            {(column) => (
              // The open row's first cell carries an accent bar, so it isn't marked by the tint alone.
              // Rows can't take a border in the separate model, so the cells draw the divider.
              <Cell className="border-b border-hairline px-2.5 py-2.75 text-ink outline-none group-last:border-b-0 first:group-data-selected:shadow-[inset_4px_0_0_var(--color-accent)] data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset">
                {renderCell(item.row, column.id)}
              </Cell>
            )}
          </Row>
        )}
      </TableBody>
    </AriaTable>
  );
}
