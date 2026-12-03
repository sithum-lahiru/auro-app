import { formatRecent, formatTime } from "../../utils/format";
import { cx } from "./class-names";

export type TimeFormat = "full" | "recent";
export type TimeVariant = "plain" | "mono" | "muted";

/**
 * A timestamp from the API, as a `<time>` with the timestamp in `dateTime`, so
 * a machine reads the exact moment whatever the text says (AURO-191 design.md,
 * decision 7). A length of time, such as Approvals' Waiting, isn't one of these.
 */
export type TimeProps = {
  /** An ISO timestamp from the API. */
  at: string;
  /** "full" is `formatTime`, and "recent" is `formatRecent` with the full time as its title. */
  format?: TimeFormat;
  /** "mono" is `font-mono`, and "muted" is `text-ink-muted`. */
  variant?: TimeVariant;
  className?: string;
};

const variants: Record<TimeVariant, string | false> = {
  plain: false,
  mono: "font-mono",
  muted: "text-ink-muted",
};

export function Time({ at, format = "full", variant = "plain", className }: TimeProps) {
  const full = formatTime(at);
  // A recent time may show the time alone, so its title carries the date.
  const recent = format === "recent";
  return (
    <time
      dateTime={at}
      title={recent ? full : undefined}
      className={cx(variants[variant], className) || undefined}
    >
      {recent ? formatRecent(at) : full}
    </time>
  );
}
