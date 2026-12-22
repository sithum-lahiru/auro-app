import type { ReactNode, Ref } from "react";
import { Heading } from "../ui";

export type PageHeaderProps = {
  title: string;
  /** Buttons or links for the whole screen, on the right. Rendered only when given. */
  actions?: ReactNode;
  /**
   * Given when a Section may move focus to the title, such as when what had
   * focus leaves the screen. As on EmptyState, it takes focus from script, not
   * from Tab, and shows no ring.
   */
  titleRef?: Ref<HTMLHeadingElement>;
};

/** The top of a screen: its one `h1` and its actions. */
export function PageHeader({ title, actions, titleRef }: PageHeaderProps) {
  return (
    <header className="flex items-start justify-between gap-4">
      <Heading level={1} size="page" ref={titleRef} tabIndex={titleRef ? -1 : undefined}>
        {title}
      </Heading>
      {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
    </header>
  );
}
