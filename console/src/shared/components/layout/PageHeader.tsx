import type { ReactNode, Ref } from "react";
import { cx } from "../ui/class-names";

export type PageHeaderProps = {
  title: string;
  description?: string;
  /** Buttons or links for the whole screen, on the right. Rendered only when given. */
  actions?: ReactNode;
  /**
   * Given when a Section may move focus to the title, such as when what had
   * focus leaves the screen. As on EmptyState, it takes focus from script, not
   * from Tab, and shows no ring.
   */
  titleRef?: Ref<HTMLHeadingElement>;
};

/** The top of a screen: its one `h1`, a line on what it's for, and its actions. */
export function PageHeader({ title, description, actions, titleRef }: PageHeaderProps) {
  return (
    <header className="flex items-start justify-between gap-4">
      <div className="flex flex-col gap-1">
        <h1
          ref={titleRef}
          tabIndex={titleRef ? -1 : undefined}
          className={cx(
            "text-2xl font-semibold text-accent-text",
            titleRef ? "outline-none" : undefined,
          )}
        >
          {title}
        </h1>
        {description ? <p className="text-md text-ink-muted">{description}</p> : null}
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
    </header>
  );
}
