import { cx } from "./class-names";

export type ChipTone = "neutral" | "success" | "warning" | "danger";

/**
 * A short result, such as "Blocked". The text always carries the meaning, and
 * the tone only repeats it, so nothing is said by colour alone.
 */
export type ChipProps = {
  tone?: ChipTone;
  children: string;
  className?: string;
};

// A chip never breaks onto two lines, however narrow its cell.
const base =
  "inline-flex items-center gap-1.5 rounded-pill px-2.5 py-0.5 text-sm font-medium whitespace-nowrap";

// Soft tints with their text colour, from Type B's roles. Teal stands in for
// success, since the package has no green.
const tones: Record<ChipTone, string> = {
  neutral: "bg-surface-2 text-ink-muted",
  success: "bg-accent-soft text-accent-text",
  warning: "bg-warn-soft text-warn-text",
  danger: "bg-danger-soft text-danger-text",
};

export function Chip({ tone = "neutral", children, className }: ChipProps) {
  return <span className={cx(base, tones[tone], className)}>{children}</span>;
}
