import type { ReactNode, Ref } from "react";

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
   */
  titleRef?: Ref<HTMLHeadingElement>;
};

/**
 * The empty branch of a Section (ADR-017): what a screen says when there is
 * nothing to show. Props in, nothing fetched.
 */
export function EmptyState({ title, description, action, titleRef }: EmptyStateProps) {
  return (
    <section className="flex flex-col items-center gap-2 rounded-panel border border-line bg-surface px-6 py-10 text-center">
      <h2
        ref={titleRef}
        tabIndex={titleRef ? -1 : undefined}
        className={
          titleRef
            ? "text-base font-semibold text-ink outline-none"
            : "text-base font-semibold text-ink"
        }
      >
        {title}
      </h2>
      {description ? <p className="max-w-prose text-sm text-ink-muted">{description}</p> : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </section>
  );
}
