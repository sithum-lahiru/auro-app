import { Icon, Link, Tooltip } from "../../../shared/components/ui";
import type { Screen } from "../constants/screens";

export type SidebarProps = {
  screens: Screen[];
  currentPath: string;
  /** Approvals waiting, beside the item that shows it. None, or 0, shows no count. */
  waiting?: number;
  /** Shows only the icons. */
  isCollapsed?: boolean;
};

/**
 * The primary navigation: one plain list, with no headings, so a page's outline
 * starts at its own `h1` (AURO-191). An item with an `href` is a live link; the
 * rest are disabled links. The count is hidden from screen readers and spoken as
 * part of the link's name instead, as "Access Control, 3 waiting". Each item's
 * icon is hidden too.
 *
 * Collapsed, it shows only icons, with the count on the icon's corner. The names
 * stay for screen readers, and show as tooltips.
 */
export function Sidebar({ screens, currentPath, waiting, isCollapsed = false }: SidebarProps) {
  const variant = isCollapsed ? "sidebar-icon" : "sidebar";
  const labelClass = isCollapsed ? "sr-only" : "flex-1";
  return (
    <nav aria-label="Primary">
      <ul className="flex flex-col gap-1">
        {screens.map((screen) => (
          // React Aria gives a disabled link no tooltip, so the browser's own names it.
          <li
            key={screen.label}
            title={isCollapsed && !screen.href ? `${screen.label} (not available yet)` : undefined}
          >
            {screen.href ? (
              <Tooltip text={screen.label} isDisabled={!isCollapsed}>
                <Link href={screen.href} variant={variant} isCurrent={currentPath === screen.href}>
                  <Icon name={screen.icon} className="size-3.5" />
                  <span className={labelClass}>
                    {screen.label}
                    {screen.showsWaiting && waiting ? (
                      <span className="sr-only">, {waiting} waiting</span>
                    ) : null}
                  </span>
                  {/* The open item is white, so its count is tinted. The others' is white on the lavender. */}
                  {screen.showsWaiting && waiting ? (
                    <span
                      aria-hidden="true"
                      className={`rounded-full text-center font-medium text-accent-text ${currentPath === screen.href ? "bg-accent-tint" : "bg-raised"} ${isCollapsed ? "absolute top-0.5 right-1 min-w-4 px-1 text-2xs leading-4" : "min-w-5 px-1.5 text-sm leading-5"}`}
                    >
                      {waiting}
                    </span>
                  ) : null}
                </Link>
              </Tooltip>
            ) : (
              <Link variant={variant} isDisabled>
                <Icon name={screen.icon} className="size-3.5" />
                <span className={labelClass}>{screen.label}</span>
              </Link>
            )}
          </li>
        ))}
      </ul>
    </nav>
  );
}
