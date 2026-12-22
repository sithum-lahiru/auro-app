import { Icon, Link } from "../../../shared/components/ui";
import type { Screen } from "../constants/screens";

export type SidebarProps = {
  screens: Screen[];
  currentPath: string;
  /** Approvals waiting, beside the item that shows it. None, or 0, shows no count. */
  waiting?: number;
};

/**
 * The primary navigation: one plain list, with no headings, so a page's outline
 * starts at its own `h1` (AURO-191). An item with an `href` is a live link; the
 * rest are disabled links. The count is hidden from screen readers and spoken as
 * part of the link's name instead, as "Access control, 3 waiting". Each item's
 * icon is hidden too.
 */
export function Sidebar({ screens, currentPath, waiting }: SidebarProps) {
  return (
    <nav aria-label="Primary">
      <ul className="flex flex-col gap-1">
        {screens.map((screen) => (
          <li key={screen.label}>
            {screen.href ? (
              <Link href={screen.href} variant="sidebar" isCurrent={currentPath === screen.href}>
                <Icon name={screen.icon} className="size-5" />
                {screen.showsWaiting && waiting ? (
                  <>
                    <span className="flex-1">
                      {screen.label}
                      <span className="sr-only">, {waiting} waiting</span>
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
    </nav>
  );
}
