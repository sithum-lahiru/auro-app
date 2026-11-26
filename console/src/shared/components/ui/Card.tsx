import { type PropsWithChildren, useId } from "react";
import { cx } from "./class-names";

export type CardPadding = "normal" | "none";

/**
 * A surface with an optional title above its content, with no rule between them.
 * `padding="none"` lets a table run edge to edge.
 */
export type CardProps = PropsWithChildren<{
  title?: string;
  padding?: CardPadding;
  className?: string;
}>;

const paddings: Record<CardPadding, string> = {
  // first: pads the top only when there is no title above.
  normal: "px-4.5 pb-4.5 first:pt-4.5",
  none: "",
};

export function Card({ title, padding = "normal", className, children }: CardProps) {
  const titleId = useId();
  return (
    <section
      aria-labelledby={title ? titleId : undefined}
      className={cx("flex flex-col gap-3 rounded-panel border border-line bg-surface", className)}
    >
      {title ? (
        <h2 id={titleId} className="px-4.5 pt-4.5 text-lg font-semibold text-ink">
          {title}
        </h2>
      ) : null}
      <div className={paddings[padding]}>{children}</div>
    </section>
  );
}
