import { Fragment, type ReactNode } from "react";
import { cx } from "./class-names";

/**
 * One row. `mono` is for IDs and hashes, which read better in a fixed-width font.
 * `id` keys the row; give one when two rows share a label.
 */
export type DescriptionItem = {
  id?: string;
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
    <dl className={cx("grid grid-cols-[max-content_1fr] gap-x-6 gap-y-4 text-sm", className)}>
      {items.map((item) => (
        <Fragment key={item.id ?? item.label}>
          <dt className="text-ink-muted">{item.label}</dt>
          <dd className={cx("font-medium text-ink", item.mono && "font-mono break-all")}>
            {item.value}
          </dd>
        </Fragment>
      ))}
    </dl>
  );
}
