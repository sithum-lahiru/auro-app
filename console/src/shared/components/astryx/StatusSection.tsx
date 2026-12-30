import type { ReactNode } from "react";
import { cx } from "../ui/class-names";
import { TableBar, type TableBarProps } from "./TableBar";

export type StatusSectionProps = {
  /** What's listed, for screen readers: "4 not reviewed". */
  label: string;
  /** The status tabs, along the top of the card. None when the status is a column. */
  tabs?: ReactNode;
  /** The search, and any filters, export and main button. */
  bar: TableBarProps;
  children: ReactNode;
};

/** A table in a white card, under its search, with its status tabs, if any, along the top. */
export function StatusSection({ label, tabs, bar, children }: StatusSectionProps) {
  return (
    // Clipped, so the open tab's shadow stays inside the rounded corners. Not
    // overflow-hidden, which would stop the table's bulk actions from sticking.
    <section
      aria-label={label}
      className="overflow-clip rounded-panel border border-line bg-surface"
    >
      {tabs}
      {/* The table reaches the card's edges, so its lines run the full width. Its cells'
          own padding keeps the words in line with what's above. */}
      <div className="flex min-h-100 flex-col gap-4 px-3 pt-3 pb-1 [&_.astryx-table-scroll-wrapper]:-mx-3 [&_.astryx-table-scroll-wrapper]:w-[calc(100%+--spacing(6))]">
        <div className={cx("pb-2", tabs !== undefined && "pt-4")}>
          <TableBar {...bar} />
        </div>
        {children}
      </div>
    </section>
  );
}
