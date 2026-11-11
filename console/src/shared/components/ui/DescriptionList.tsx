import { Fragment, type ReactNode } from "react";
import { cx } from "./class-names";

/** One row. `mono` is for IDs and hashes, which read better in a fixed-width font. */
export type DescriptionItem = {
  label: string;
  value: ReactNode;
  mono?: boolean;
};

export type DescriptionListProps = {
  items: DescriptionItem[];
  className?: string;
};

export function DescriptionList({ items, className }: DescriptionListProps) {
  return (
    <dl className={cx("grid grid-cols-[max-content_1fr] gap-x-6 gap-y-2 text-sm", className)}>
      {items.map((item) => (
        <Fragment key={item.label}>
          <dt className="text-ink-muted">{item.label}</dt>
          <dd className={item.mono ? "font-mono break-all text-ink" : "text-ink"}>{item.value}</dd>
        </Fragment>
      ))}
    </dl>
  );
}
