import type { ReactNode, Ref } from "react";
import { Heading } from "../ui";
import { cx } from "../ui/class-names";

/** `boxed` draws its own panel. `bare` draws none, for a state inside a table row or a card. */
export type EmptyStateVariant = "boxed" | "bare";

const variants: Record<EmptyStateVariant, string> = {
  boxed: "rounded-panel border border-line bg-surface py-10",
  bare: "py-6",
};

export type EmptyStateProps = {
  title: string;
  description?: string;
  /** A way out, such as a link or a button. Rendered only when given. */
  action?: ReactNode;
  /**
   * Given when the Section may move focus here, such as after the last row
   * leaves a list. The title then takes focus from script, but not from Tab.
   * It shows no ring on purpose: a screen reader reads the title out, and a
   * heading isn't a control, so a ring would suggest it can be acted on.
   * `Heading` drops its outline whenever it has a `tabIndex`.
   */
  titleRef?: Ref<HTMLHeadingElement>;
  variant?: EmptyStateVariant;
};

/**
 * The empty branch of a Section (ADR-017): what a screen says when there is
 * nothing to show. Props in, nothing fetched. It's a plain box, not a section:
 * a section with no name tells a screen reader nothing, and the heading
 * already says what this is.
 */
export function EmptyState({
  title,
  description,
  action,
  titleRef,
  variant = "boxed",
}: EmptyStateProps) {
  return (
    <div className={cx("flex flex-col items-center gap-2 px-6 text-center", variants[variant])}>
      <Heading level={2} size="base" ref={titleRef} tabIndex={titleRef ? -1 : undefined}>
        {title}
      </Heading>
      {description ? <p className="max-w-prose text-sm text-ink-muted">{description}</p> : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </div>
  );
}
