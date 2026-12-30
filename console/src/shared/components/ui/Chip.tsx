import { cx } from "./class-names";
import { Icon, type IconName } from "./Icon";
import { StatusCircle } from "./StatusCircle";

export type ChipTone = "neutral" | "success" | "warning" | "danger" | "info" | "asked";

/**
 * A short result, such as "Blocked", after a circle like the one on its tab. The
 * text always carries the meaning, and the tone only repeats it, so nothing is
 * said by colour alone.
 */
export type ChipProps = {
  tone?: ChipTone;
  children: string;
  /** After the text, such as "info" on a chip whose tooltip says more. */
  icon?: IconName;
  className?: string;
};

// A chip never breaks onto two lines, however narrow its cell.
const base =
  "inline-flex items-center gap-1 rounded-pill px-2 py-0.75 text-sm font-medium whitespace-nowrap";

// Soft tints with their text colour, from Auro's roles.
const tones: Record<ChipTone, string> = {
  neutral: "bg-surface-2 text-ink-muted",
  success: "bg-positive-soft text-positive-text",
  warning: "bg-warn-tint text-warn-text",
  danger: "bg-danger-soft text-danger-text",
  info: "bg-info-soft text-info-text",
  asked: "bg-asked-soft text-asked-text",
};

export function Chip({ tone = "neutral", children, icon, className }: ChipProps) {
  return (
    <span className={cx(base, tones[tone], className)}>
      <StatusCircle tone={tone} className="size-1.75" />
      {children}
      {icon ? <Icon name={icon} className="size-3" /> : null}
    </span>
  );
}
