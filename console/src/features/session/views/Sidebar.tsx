import { useId } from "react";
import { Link } from "../../../shared/components/ui";
import type { ScreenGroup } from "../constants/screens";
import { ScreenIcon } from "./ScreenIcon";

export type SidebarProps = {
  groups: ScreenGroup[];
  currentPath: string;
  /** Approvals waiting, beside the item that shows it. None, or 0, shows no count. */
  waiting?: number;
};

/**
 * The primary navigation: one list per group, under its visible heading. An
 * item with an `href` is a live link; the rest are disabled links. The count is
 * hidden from screen readers and spoken as part of the link's name instead, as
 * "Approvals, 3 waiting". Each item's icon is hidden too.
 */
export function Sidebar({ groups, currentPath, waiting }: SidebarProps) {
  const idPrefix = useId();
  return (
    <nav aria-label="Primary" className="flex flex-col">
      {groups.map((group, index) => {
        const headingId = `${idPrefix}-${index}`;
        return (
          <div key={group.label} className="flex flex-col">
            <h2 id={headingId} className="px-2.5 pt-3 pb-1 text-xs font-semibold text-ink-muted">
              {group.label}
            </h2>
            <ul aria-labelledby={headingId} className="flex flex-col gap-0.5">
              {group.screens.map((screen) => (
                <li key={screen.label}>
                  {screen.href ? (
                    <Link
                      href={screen.href}
                      variant="sidebar"
                      isCurrent={currentPath === screen.href}
                    >
                      <ScreenIcon name={screen.icon} />
                      {screen.showsWaiting && waiting ? (
                        <>
                          <span className="flex-1">
                            {screen.label}
                            <span className="sr-only">, {waiting} waiting</span>
                          </span>
                          <span
                            aria-hidden="true"
                            className="rounded-tag bg-brand-soft px-1.5 font-mono text-xs font-medium text-brand-text"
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
                      <ScreenIcon name={screen.icon} />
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
