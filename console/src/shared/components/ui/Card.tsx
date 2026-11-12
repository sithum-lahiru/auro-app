import { type PropsWithChildren, useId } from "react";
import { cx } from "./class-names";

export type CardPadding = "normal" | "none";

/** A surface with an optional title. `padding="none"` lets a table run edge to edge. */
export type CardProps = PropsWithChildren<{
  title?: string;
  padding?: CardPadding;
  className?: string;
}>;

const paddings: Record<CardPadding, string> = {
  normal: "p-4",
  none: "",
};

export function Card({ title, padding = "normal", className, children }: CardProps) {
  const titleId = useId();
  return (
    <section
      aria-labelledby={title ? titleId : undefined}
      className={cx("flex flex-col rounded-panel border border-line bg-surface", className)}
    >
      {title ? (
        <h2 id={titleId} className="border-b border-line px-4 py-3 text-sm font-semibold text-ink">
          {title}
        </h2>
      ) : null}
      <div className={paddings[padding]}>{children}</div>
    </section>
  );
}
