import { type PointerEvent, type ReactNode, useRef } from "react";
import {
  Table as AriaTable,
  Cell,
  Column,
  Row,
  TableBody,
  TableHeader,
} from "react-aria-components";
import { cx } from "./class-names";

export type TableColumn = {
  id: string;
  name: string;
  isRowHeader?: boolean;
  /** Keeps the header and every cell of the column on one line. */
  noWrap?: boolean;
};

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

// The least a table takes up, so a short list doesn't leave a thin strip. It's a
// box around the table, because a table given a height stretches its rows to fill it.
const box = "min-h-100 w-full";

const variants: Record<TableVariant, string> = {
  framed: "overflow-x-auto rounded-panel border border-line bg-surface",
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
  // A mouse selects a row on pointerdown, and the browser focuses the pressed
  // cell just after. A panel opened in between would lose its focus to that
  // cell, so a row pressed with a pointer opens when the press ends.
  const pressing = useRef(false);
  const openOnRelease = useRef<(() => void) | null>(null);
  const trackPress = (press: PointerEvent) => {
    // Only the primary button selects. Another button's release may never come,
    // as when a context menu opens, and would leave the next open waiting.
    if (press.button !== 0) return;
    pressing.current = true;
    // A press ends when it's released or cancelled. It also ends, and opens
    // nothing, when a context menu or a native drag starts, as the browser may
    // send no release after either: a ctrl+click on a Mac, or a dragged link.
    const endings = ["pointerup", "pointercancel", "contextmenu", "dragstart"];
    const end = (event: Event) => {
      for (const ending of endings) document.removeEventListener(ending, end, true);
      pressing.current = false;
      const open = openOnRelease.current;
      openOnRelease.current = null;
      if (event.type === "pointerup") open?.();
    };
    for (const ending of endings) document.addEventListener(ending, end, true);
  };
  return (
    <div className={cx(box, variants[variant], className)}>
      <AriaTable
        aria-label={ariaLabel}
        onPointerDownCapture={trackPress}
        selectionMode={onRowAction ? "single" : "none"}
        selectedKeys={selectedKey ? [selectedKey] : []}
        disallowEmptySelection
        onSelectionChange={(keys) => {
          if (keys === "all") return;
          const [key] = keys;
          if (key === undefined) return;
          const open = () => onRowAction?.(String(key));
          if (pressing.current) openOnRelease.current = open;
          else open();
        }}
        className="w-full border-separate border-spacing-0 text-base"
      >
        <TableHeader columns={columns}>
          {(column) => (
            <Column
              id={column.id}
              isRowHeader={column.isRowHeader}
              className={cx(
                "border-b-2 border-hairline px-2.5 py-2 first:pl-4.5 last:pr-4.5 text-left text-sm font-medium text-ink-subtle outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset",
                column.noWrap && "whitespace-nowrap",
              )}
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
              // The ring is the row's, whether the row or one of its cells has keyboard focus.
              // It's an outline, drawn inside the row, because WebKit paints no box shadow on a table row.
              className={cx(
                "group outline-none data-focus-visible:outline-2 data-focus-visible:-outline-offset-2 data-focus-visible:outline-focus data-focus-visible:outline-solid data-focus-visible-within:outline-2 data-focus-visible-within:-outline-offset-2 data-focus-visible-within:outline-focus data-focus-visible-within:outline-solid data-hovered:bg-table-hover data-selected:bg-accent-soft",
                onRowAction ? "cursor-pointer" : "cursor-default",
              )}
            >
              {(column) => (
                // The open row's first cell carries an accent bar, so it isn't marked by the tint alone.
                // Rows can't take a border in the separate model, so the cells draw the divider.
                // It sits under the ring's bottom edge, so it takes the ring's colour while the row is ringed.
                <Cell
                  className={cx(
                    "border-b border-hairline px-2.5 py-3.25 first:pl-4.5 last:pr-4.5 text-ink outline-none group-last:border-b-0 group-data-focus-visible-within:border-focus first:group-data-selected:shadow-[inset_4px_0_0_var(--color-accent)]",
                    column.noWrap && "whitespace-nowrap",
                  )}
                >
                  {renderCell(item.row, column.id)}
                </Cell>
              )}
            </Row>
          )}
        </TableBody>
      </AriaTable>
    </div>
  );
}
