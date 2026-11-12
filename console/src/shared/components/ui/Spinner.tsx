import { ProgressBar } from "react-aria-components";
import { cx } from "./class-names";

/** Something is loading. The label names what, for screen readers. */
export type SpinnerProps = {
  label: string;
  className?: string;
};

export function Spinner({ label, className }: SpinnerProps) {
  return (
    <ProgressBar isIndeterminate aria-label={label} className={cx("inline-flex", className)}>
      <span
        aria-hidden="true"
        className="size-5 animate-spin rounded-pill border-2 border-line border-t-accent motion-reduce:animate-none"
      />
    </ProgressBar>
  );
}
