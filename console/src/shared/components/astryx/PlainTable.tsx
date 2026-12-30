import { cx } from "../ui/class-names";

export type PlainTableProps = {
  label: string;
  columns: string[];
  rows: (string | number)[][];
  /** The columns that hold numbers, by place. */
  numbers?: number[];
  /** Tighter, and on one line a row, as a spreadsheet is. */
  isSheet?: boolean;
};

/**
 * A table that's only read, in the report and in a file's preview. Its headings
 * don't sort, so it always shows the rows in the order the file has them.
 */
export function PlainTable({ label, columns, rows, numbers, isSheet }: PlainTableProps) {
  const cell = (index: number) =>
    cx(
      isSheet ? "px-2.5 py-1.5 whitespace-nowrap" : "py-2 pr-4 whitespace-pre-line",
      numbers?.includes(index) ? "text-right" : "text-left",
    );
  return (
    <section
      aria-label={label}
      // It can scroll sideways, so a keyboard must reach it.
      // biome-ignore lint/a11y/noNoninteractiveTabindex: as above.
      tabIndex={0}
      className="overflow-x-auto rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-focus"
    >
      <table className="w-full border-collapse text-sm text-ink">
        <thead>
          <tr className="border-b-2 border-line">
            {columns.map((column, index) => (
              <th
                key={column}
                scope="col"
                className={cx(cell(index), "align-bottom font-semibold text-ink-subtle")}
              >
                {column}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.join("|")} className="border-b border-hairline last:border-b-0">
              {row.map((value, index) => (
                <td key={columns[index]} className={cx(cell(index), "align-top")}>
                  {value}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
