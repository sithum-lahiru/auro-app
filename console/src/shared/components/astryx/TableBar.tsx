import type { ReactNode } from "react";
import { ExportMenu, type ExportMenuProps } from "./ExportMenu";
import { SearchBox, type SearchBoxProps } from "./SearchBox";

export type TableBarProps = {
  /** Every table has one. */
  search: SearchBoxProps;
  /** Dropdowns that narrow the list, after the search. */
  filters?: ReactNode;
  /** The dropdown of days or hours to show, beside the export. */
  dates?: ReactNode;
  /** For a table whose list can be saved as a file. */
  exportAs?: ExportMenuProps;
  /** The main button, at the right end. */
  action?: ReactNode;
};

/** The controls over a table: what finds a row on the left, and the rest at the right end. */
export function TableBar({ search, filters, dates, exportAs, action }: TableBarProps) {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <SearchBox {...search} />
      {filters}
      {dates || exportAs || action ? (
        // Still at the right end when a narrow window puts it on its own line.
        <div className="ml-auto flex items-center gap-3">
          {dates}
          {exportAs ? <ExportMenu {...exportAs} /> : null}
          {action}
        </div>
      ) : null}
    </div>
  );
}
