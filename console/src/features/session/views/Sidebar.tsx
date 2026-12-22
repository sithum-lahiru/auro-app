import { useId } from "react";
import { Icon, Link } from "../../../shared/components/ui";
import { cx } from "../../../shared/components/ui/class-names";
import type { ScreenGroup } from "../constants/screens";

export type SidebarProps = {
  groups: ScreenGroup[];
  currentPath: string;
  /** How many things wait for this person, beside the item that shows it. None, or 0, shows no count. */
  waiting?: number;
};

/**
 * The primary navigation: one list per group, named by the label above it. The
 * label is plain text, not a heading, so a page's outline starts at its own
 * `h1` (AURO-191). An item with an `href` is a live link; the rest are
 * disabled links. The count is
 * hidden from screen readers and spoken as part of the link's name instead, as
 * "Access control, 3 waiting for you". Each item's icon is hidden too. The
 * first group, with the daily screens, sits on a raised card.
 */
export function Sidebar({ groups, currentPath, waiting }: SidebarProps) {
  const idPrefix = useId();
  return (
    <nav aria-label="Primary" className="flex flex-col gap-2">
      {groups.map((group, index) => {
        const labelId = `${idPrefix}-${index}`;
        return (
          <div
            key={group.label}
            className={cx(
              "flex flex-col rounded-panel border p-1.5",
              index === 0 ? "border-line bg-raised shadow-sm" : "border-transparent",
            )}
          >
            <p id={labelId} className="px-2.5 pt-1 pb-1.5 text-sm text-ink-muted">
              {group.label}
            </p>
            <ul aria-labelledby={labelId} className="flex flex-col gap-0.5">
              {group.screens.map((screen) => (
                <li key={screen.label}>
                  {screen.href ? (
                    <Link
                      href={screen.href}
                      variant="sidebar"
                      isCurrent={currentPath === screen.href}
                    >
                      <Icon name={screen.icon} className="size-5" />
                      {screen.showsWaiting && waiting ? (
                        <>
                          <span className="flex-1">
                            {screen.label}
                            <span className="sr-only">, {waiting} waiting for you</span>
                          </span>
                          <span
                            aria-hidden="true"
                            className="min-w-5 rounded-tag bg-accent px-1.5 text-center text-sm leading-5 font-medium text-accent-ink"
                          >
                            {waiting}
                          </span>
                        </>
                      ) : (
                        screen.label
                      )}
                    </Link>
                  ) : (
                    <Link variant="sidebar" isDisabled>
                      <Icon name={screen.icon} className="size-5" />
                      {screen.label}
                    </Link>
                  )}
                </li>
              ))}
            </ul>
          </div>
        );
      })}
    </nav>
  );
}
