import { useId } from "react";
import { Icon, Link } from "../../../shared/components/ui";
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
 * "Access control, 3 waiting for you". Each item's icon is hidden too.
 */
export function Sidebar({ groups, currentPath, waiting }: SidebarProps) {
  const idPrefix = useId();
  return (
    <nav aria-label="Primary" className="flex flex-col">
      {groups.map((group, index) => {
        const labelId = `${idPrefix}-${index}`;
        return (
          <div key={group.label} className="flex flex-col">
            <p id={labelId} className="px-2.5 pt-3.5 pb-1 text-base text-ink-muted">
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
                            className="min-w-5.5 rounded-pill bg-accent px-1.5 text-center text-base leading-5 font-semibold text-accent-ink"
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
