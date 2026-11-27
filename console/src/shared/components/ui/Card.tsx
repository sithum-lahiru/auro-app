import { type PropsWithChildren, type ReactNode, useId } from "react";
import { cx } from "./class-names";

export type CardPadding = "normal" | "none";
export type CardTone = "plain" | "review";

/**
 * A surface with an optional title above its content, with no rule between them.
 * `padding="none"` lets a table run edge to edge. `aside` sits at the title's
 * right, such as a link or a count, and shows only with a title.
 * `tone="review"` is the brand's "needs review" tint, for something waiting on
 * a person, such as the Overview's pending banner.
 */
export type CardProps = PropsWithChildren<{
  title?: string;
  aside?: ReactNode;
  padding?: CardPadding;
  tone?: CardTone;
  className?: string;
}>;

const paddings: Record<CardPadding, string> = {
  // first: pads the top only when there is no title above.
  normal: "px-4.5 pb-4.5 first:pt-4.5",
  none: "",
};

const tones: Record<CardTone, string> = {
  plain: "bg-surface",
  review: "bg-brand-soft",
};

export function Card({
  title,
  aside,
  padding = "normal",
  tone = "plain",
  className,
  children,
}: CardProps) {
  const titleId = useId();
  return (
    <section
      aria-labelledby={title ? titleId : undefined}
      className={cx("flex flex-col gap-3 rounded-panel border border-line", tones[tone], className)}
    >
      {title ? (
        <div className="flex items-baseline gap-2.5 px-4.5 pt-4.5">
          <h2 id={titleId} className="text-lg font-semibold text-ink">
            {title}
          </h2>
          {aside ? <div className="ml-auto text-sm text-ink-muted">{aside}</div> : null}
        </div>
      ) : null}
      <div className={paddings[padding]}>{children}</div>
    </section>
  );
}
