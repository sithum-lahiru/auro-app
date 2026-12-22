import type { PropsWithChildren } from "react";
import { Link as AriaLink } from "react-aria-components";
import { cx } from "./class-names";

export type LinkVariant = "inline" | "sidebar" | "sidebar-icon";

/**
 * Navigates through RouterBridge, so the page doesn't reload. With `download`,
 * React Aria leaves the click to the browser, as for evidence packs.
 *
 * With `isDisabled` and no `href`, React Aria renders a `span` with the link
 * role and `aria-disabled`, out of the tab order: a screen that isn't built yet.
 */
export type LinkProps = PropsWithChildren<
  {
    variant?: LinkVariant;
    download?: boolean;
    isCurrent?: boolean;
    className?: string;
  } & ({ href: string; isDisabled?: false } | { href?: undefined; isDisabled: true })
>;

const base =
  "outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas";

// A live sidebar item is in ink and a disabled one in muted ink, with no hover.
// Muted ink on the surface is 7.29:1 in light and 6.32:1 in dark (tokens.css).
const sidebarItem =
  "flex min-h-9 items-center rounded-md py-1.5 text-md text-ink data-hovered:bg-raised/60 data-current:bg-raised data-current:data-hovered:bg-raised data-current:font-medium data-current:shadow-sm data-disabled:cursor-default data-disabled:bg-transparent data-disabled:text-ink-muted";

const variants: Record<LinkVariant, string> = {
  inline:
    "rounded-sm text-accent-text underline underline-offset-2 data-disabled:cursor-default data-disabled:text-ink-muted data-disabled:no-underline data-hovered:no-underline",
  sidebar: `${sidebarItem} gap-2.5 px-2.5`,
  // Collapsed: only the icon shows, in the middle of a 44px item.
  "sidebar-icon": `${sidebarItem} relative px-3.5`,
};

export function Link({
  href,
  variant = "inline",
  download,
  isCurrent,
  isDisabled,
  className,
  children,
}: LinkProps) {
  return (
    <AriaLink
      href={href}
      download={download}
      isDisabled={isDisabled}
      aria-current={isCurrent ? "page" : undefined}
      className={cx(base, variants[variant], className)}
    >
      {children}
    </AriaLink>
  );
}
