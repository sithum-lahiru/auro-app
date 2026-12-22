import { type ReactNode, useEffect, useRef } from "react";
import {
  Table as AriaTable,
  Cell,
  Column,
  Row,
  TableBody,
  TableHeader,
} from "react-aria-components";
import { Button } from "./Button";
import { cx } from "./class-names";
import type { TableColumn } from "./Table";

export type GroupedTableRow = {
  id: string;
  cells: Record<string, ReactNode>;
};

export type GroupedTableLoadMore = {
  isLoading: boolean;
  onLoadMore: () => void;
  /** The Problem's title when the last Load more failed. Pressing it again retries. */
  error?: string;
};

export type GroupedTableGroup = {
  id: string;
  heading: string;
  rows: GroupedTableRow[];
  /** Shown in place of the rows, such as a spinner, an error or an empty state. */
  state?: ReactNode;
  /** The group's own Load more, while it has more pages. */
  loadMore?: GroupedTableLoadMore;
};

export type GroupedTableProps = {
  "aria-label": string;
  columns: TableColumn[];
  groups: GroupedTableGroup[];
  className?: string;
};

// A row's key in the grid, so two groups can hold the same id.
const rowKey = (groupId: string, rowId: string) => `${groupId}/${rowId}`;

/**
 * One read-only grid of several lists, each a row group that loads, pages and
 * fails on its own. A group is a heading row, then its rows or its state row,
 * then its Load more row, the heading, state and Load more each one cell
 * spanning the columns. After a group's Load more, focus moves to that group's
 * first new row, as in `LoadMoreTable`.
 */
export function GroupedTable({
  "aria-label": ariaLabel,
  columns,
  groups,
  className,
}: GroupedTableProps) {
  const tableRef = useRef<HTMLTableElement>(null);
  const firstNewRow = useRef<{ groupId: string; index: number } | null>(null);
  useEffect(() => {
    const pending = firstNewRow.current;
    if (pending === null) return;
    const row = groups.find((group) => group.id === pending.groupId)?.rows[pending.index];
    if (row === undefined) return;
    const key = CSS.escape(rowKey(pending.groupId, row.id));
    // React Aria renders a collection's rows a frame after the data arrives.
    // The groups are often built inline, so a render in between cancels the
    // frame, and the next run schedules it again until it lands.
    const frame = requestAnimationFrame(() => {
      firstNewRow.current = null;
      tableRef.current?.querySelector<HTMLElement>(`[role="row"][data-key="${key}"]`)?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [groups]);

  const span = columns.length;
  return (
    // A box around the table takes the least height, as in `Table`.
    <div
      className={cx(
        "min-h-100 w-full overflow-x-auto rounded-panel border border-line bg-surface",
        className,
      )}
    >
      <AriaTable
        ref={tableRef}
        aria-label={ariaLabel}
        selectionMode="none"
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
        <TableBody>
          {groups.flatMap((group) => [
            <Row key={`${group.id}-heading`} id={`${group.id}-heading`} className={rowClass}>
              <Cell
                colSpan={span}
                className={cx(cellClass, "bg-surface-2 py-2 text-sm font-medium text-ink-muted")}
              >
                {group.heading}
              </Cell>
            </Row>,
            ...(group.state !== undefined
              ? [
                  <Row key={`${group.id}-state`} id={`${group.id}-state`} className={rowClass}>
                    <Cell colSpan={span} className={cellClass}>
                      {group.state}
                    </Cell>
                  </Row>,
                ]
              : group.rows.map((row) => (
                  <Row
                    key={rowKey(group.id, row.id)}
                    id={rowKey(group.id, row.id)}
                    columns={columns}
                    className={rowClass}
                  >
                    {(column) => (
                      <Cell className={cx(cellClass, column.noWrap && "whitespace-nowrap")}>
                        {row.cells[column.id]}
                      </Cell>
                    )}
                  </Row>
                ))),
            ...(group.state === undefined && group.loadMore
              ? [
                  <Row key={`${group.id}-more`} id={`${group.id}-more`} className={rowClass}>
                    <Cell colSpan={span} className={cellClass}>
                      <LoadMore
                        {...group.loadMore}
                        onLoadMore={() => {
                          firstNewRow.current = { groupId: group.id, index: group.rows.length };
                          group.loadMore?.onLoadMore();
                        }}
                      />
                    </Cell>
                  </Row>,
                ]
              : []),
          ])}
        </TableBody>
      </AriaTable>
    </div>
  );
}

function LoadMore({ isLoading, onLoadMore, error }: GroupedTableLoadMore) {
  return (
    <div className="flex flex-col items-center gap-2">
      {error ? (
        <p role="alert" className="text-sm text-danger-text">
          {error}
        </p>
      ) : null}
      <Button variant="secondary" isPending={isLoading} onPress={onLoadMore}>
        Load more
      </Button>
    </div>
  );
}

// The ring is the row's, as in `Table`, drawn as an outline because WebKit
// paints no box shadow on a table row.
const rowClass =
  "group cursor-default outline-none data-focus-visible:outline-2 data-focus-visible:-outline-offset-2 data-focus-visible:outline-focus data-focus-visible:outline-solid data-focus-visible-within:outline-2 data-focus-visible-within:-outline-offset-2 data-focus-visible-within:outline-focus data-focus-visible-within:outline-solid";

// Rows can't take a border in the separate model, so the cells draw the divider.
const cellClass =
  "border-b border-hairline px-2.5 py-2.75 first:pl-4.5 last:pr-4.5 text-ink outline-none group-last:border-b-0 group-data-focus-visible-within:border-focus";
