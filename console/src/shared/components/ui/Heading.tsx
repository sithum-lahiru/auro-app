import type { PropsWithChildren, Ref } from "react";
import { cx } from "./class-names";

export type HeadingLevel = 1 | 2 | 3;
export type HeadingSize = "page" | "xl" | "lg" | "base" | "sm";

/**
 * A title. `level` picks the element, for the page's outline, and `size` picks
 * the look, and neither follows the other: a card's title and an empty state's
 * are both an h2, at different sizes.
 */
export type HeadingProps = PropsWithChildren<{
  /** The element: h1, h2 or h3. It says nothing about the size. */
  level: HeadingLevel;
  /** "page" is the screen's title, at Medium, as Auro sets its headings. */
  size: HeadingSize;
  id?: string;
  ref?: Ref<HTMLHeadingElement>;
  /**
   * For a heading that takes focus from code. `Heading` then drops its own
   * outline. Only -1: a heading Tab could reach would need its ring.
   */
  tabIndex?: -1;
  className?: string;
}>;

const sizes: Record<HeadingSize, string> = {
  page: "font-display text-2xl font-normal tracking-display text-ink",
  xl: "font-display text-xl font-normal tracking-display text-ink",
  lg: "text-lg font-medium text-ink",
  base: "text-base font-medium text-ink",
  sm: "text-sm font-medium text-ink",
};

const elements = { 1: "h1", 2: "h2", 3: "h3" } as const;

export function Heading({ level, size, id, ref, tabIndex, className, children }: HeadingProps) {
  const Element = elements[level];
  return (
    <Element
      id={id}
      ref={ref}
      tabIndex={tabIndex}
      // A heading with a tabIndex is only ever focused from code, never by Tab,
      // so it shows no ring.
      className={cx(sizes[size], tabIndex !== undefined && "outline-none", className)}
    >
      {children}
    </Element>
  );
}
