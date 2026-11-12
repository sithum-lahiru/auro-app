import type { ReactNode } from "react";

export type EmptyStateProps = {
  title: string;
  description?: string;
  /** A way out, such as a link or a button. Rendered only when given. */
  action?: ReactNode;
};

/**
 * The empty branch of a Section (ADR-017): what a screen says when there is
 * nothing to show. Props in, nothing fetched.
 */
export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <section className="flex flex-col items-center gap-2 rounded-panel border border-line bg-surface px-6 py-10 text-center">
      <h2 className="text-base font-semibold text-ink">{title}</h2>
      {description ? <p className="max-w-prose text-sm text-ink-muted">{description}</p> : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </section>
  );
}
