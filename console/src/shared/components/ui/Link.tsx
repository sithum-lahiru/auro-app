import type { PropsWithChildren } from "react";
import { Link as AriaLink } from "react-aria-components";
import { cx } from "./class-names";

export type LinkVariant = "inline" | "nav";

/**
 * Navigates through RouterBridge, so the page doesn't reload. With `download`,
 * React Aria leaves the click to the browser, as for evidence packs.
 */
export type LinkProps = PropsWithChildren<{
  href: string;
  variant?: LinkVariant;
  download?: boolean;
  isCurrent?: boolean;
  className?: string;
}>;

const base =
  "rounded-sm outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas";

const variants: Record<LinkVariant, string> = {
  inline: "text-accent-text underline underline-offset-2 data-hovered:no-underline",
  nav: "px-2 py-1 text-sm font-medium text-ink-muted data-current:text-ink data-hovered:text-ink",
};

export function Link({
  href,
  variant = "inline",
  download,
  isCurrent,
  className,
  children,
}: LinkProps) {
  return (
    <AriaLink
      href={href}
      download={download}
      aria-current={isCurrent ? "page" : undefined}
      className={cx(base, variants[variant], className)}
    >
      {children}
    </AriaLink>
  );
}
