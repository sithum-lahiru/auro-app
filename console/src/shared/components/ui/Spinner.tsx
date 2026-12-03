import { ProgressBar } from "react-aria-components";
import { cx } from "./class-names";

/** Something is loading. The label names what, for screen readers. */
export type SpinnerProps = {
  label: string;
  /** Sized to the text and drawn in its colour, for inside a button. */
  inline?: boolean;
  className?: string;
};

export function Spinner({ label, inline = false, className }: SpinnerProps) {
  return (
    <ProgressBar isIndeterminate aria-label={label} className={cx("inline-flex", className)}>
      <span
        aria-hidden="true"
        className={cx(
          "animate-spin rounded-pill border-2 motion-reduce:animate-none",
          inline
            ? "size-4 border-current/30 border-t-current"
            : "size-5 border-line border-t-accent",
        )}
      />
    </ProgressBar>
  );
}
