import type { PropsWithChildren } from "react";
import { cx } from "./class-names";

export type TextVariant = "body" | "muted" | "caption" | "mono" | "number";
export type TextTone = "plain" | "danger" | "brand";

/**
 * A run of text in one of the console's repeated roles. A site uses it only
 * when a variant gives exactly the classes it needs, and a one-off stays a
 * plain element with its own classes (AURO-191 design.md, decision 2).
 */
export type TextProps = PropsWithChildren<{
  variant?: TextVariant;
  /** The element. A span by default. */
  as?: "span" | "p" | "div";
  /** The colour of a `number`. Other variants ignore it. */
  tone?: TextTone;
  className?: string;
}>;

const variants: Record<Exclude<TextVariant, "number">, string> = {
  body: "text-ink",
  muted: "text-ink-muted",
  caption: "text-sm text-ink-muted",
  mono: "font-mono",
};

// A stat tile's large number.
const number = "font-display text-2xl font-light tracking-display";
const numberTones: Record<TextTone, string> = {
  plain: "text-ink",
  danger: "text-danger-text",
  brand: "text-brand-text",
};

export function Text({
  variant = "body",
  as: Element = "span",
  tone = "plain",
  className,
  children,
}: TextProps) {
  const look = variant === "number" ? cx(number, numberTones[tone]) : variants[variant];
  return <Element className={cx(look, className)}>{children}</Element>;
}
