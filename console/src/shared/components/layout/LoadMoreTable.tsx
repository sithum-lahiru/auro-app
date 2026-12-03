import { useEffect, useRef } from "react";
import { Button, Table, type TableProps } from "../ui";

export type LoadMoreTableProps<T> = TableProps<T> & {
  hasMore: boolean;
  isLoadingMore: boolean;
  onLoadMore: () => void;
  /** The Problem's title when the last Load more failed. Pressing it again retries. */
  loadMoreError?: string;
};

/**
 * A list a page at a time, with Load more below it while there are more pages.
 * After Load more, focus moves to the first new row, so it isn't lost when the
 * button goes away with the last page.
 */
export function LoadMoreTable<T>({
  hasMore,
  isLoadingMore,
  onLoadMore,
  loadMoreError,
  ...table
}: LoadMoreTableProps<T>) {
  const containerRef = useRef<HTMLDivElement>(null);
  const firstNewRow = useRef<number | null>(null);
  const { rows, rowKey } = table;
  // Read through a ref, so an inline rowKey doesn't re-run the effect and cancel the focus.
  const rowKeyRef = useRef(rowKey);
  rowKeyRef.current = rowKey;
  useEffect(() => {
    const index = firstNewRow.current;
    const row = index === null ? undefined : rows[index];
    if (row === undefined) return;
    firstNewRow.current = null;
    const key = CSS.escape(rowKeyRef.current(row));
    // React Aria renders a collection's rows a frame after the data arrives.
    const frame = requestAnimationFrame(() =>
      containerRef.current?.querySelector<HTMLElement>(`[role="row"][data-key="${key}"]`)?.focus(),
    );
    return () => cancelAnimationFrame(frame);
  }, [rows]);

  return (
    <div ref={containerRef} className="flex flex-col gap-4">
      <Table {...table} />
      {hasMore ? (
        <div className="flex flex-col items-center gap-2">
          {loadMoreError ? (
            <p role="alert" className="text-sm text-danger-text">
              {loadMoreError}
            </p>
          ) : null}
          <Button
            variant="secondary"
            isPending={isLoadingMore}
            onPress={() => {
              firstNewRow.current = rows.length;
              onLoadMore();
            }}
          >
            Load more
          </Button>
        </div>
      ) : null}
    </div>
  );
}
