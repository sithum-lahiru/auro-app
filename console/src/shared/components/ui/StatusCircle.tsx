import type { ChipTone } from "./Chip";
import { cx } from "./class-names";

const colors: Record<ChipTone, string> = {
  neutral: "text-ink-muted",
  success: "text-positive-text",
  warning: "text-warn-mark",
  danger: "text-danger-text",
  info: "text-info-text",
  asked: "text-asked-text",
};

export type StatusCircleProps = {
  tone: ChipTone;
  /** A dotted outline, for a tab that isn't open. */
  isOutline?: boolean;
  /** For its size. */
  className: string;
};

/** A status's colour, on a tab and at the front of a chip, so both always match. */
export function StatusCircle({ tone, isOutline = false, className }: StatusCircleProps) {
  return (
    <span
      aria-hidden="true"
      className={cx(
        "block shrink-0 rounded-full border-2 border-current",
        isOutline ? "border-dotted" : "bg-current",
        colors[tone],
        className,
      )}
    />
  );
}
