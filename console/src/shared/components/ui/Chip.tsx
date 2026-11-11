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

const base = "inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium";

const tones: Record<ChipTone, string> = {
  neutral: "bg-line text-ink",
  success: "bg-success text-success-ink",
  warning: "bg-warning text-warning-ink",
  danger: "bg-danger text-danger-ink",
};

export function Chip({ tone = "neutral", children, className }: ChipProps) {
  return <span className={cx(base, tones[tone], className)}>{children}</span>;
}
