/** What a column sorts by. A row with nothing there goes last, whichever way it's sorted. */
export type SortValue = string | number | Date | undefined;

export type SortDirection = "ascending" | "descending";

// Reads a number inside words as a number, so "9 uses" comes before "35 uses".
const collator = new Intl.Collator("en", { numeric: true });

function compare(a: string | number, b: string | number) {
  if (typeof a === "number" && typeof b === "number") return a - b;
  return collator.compare(String(a), String(b));
}

/** The rows in a column's order, as a new list. Equal rows stay as they were. */
export function sortRows<T>(
  rows: T[],
  sortBy: (row: T) => SortValue,
  direction: SortDirection,
): T[] {
  const sign = direction === "ascending" ? 1 : -1;
  return rows
    .map((row) => {
      const value = sortBy(row);
      return { row, value: value instanceof Date ? value.getTime() : value };
    })
    .sort((a, b) => {
      if (a.value === undefined || b.value === undefined) {
        return Number(a.value === undefined) - Number(b.value === undefined);
      }
      return sign * compare(a.value, b.value);
    })
    .map(({ row }) => row);
}

/** A timestamp as something to sort by. */
export const timeOf = (iso?: string) => (iso ? new Date(iso) : undefined);
