import { cx } from "./class-names";

export type SkeletonWidth = "short" | "medium" | "long";

export type SkeletonProps = {
  width?: SkeletonWidth;
  className?: string;
};

// Shares of the space it sits in, so it never widens a table.
const widths: Record<SkeletonWidth, string> = {
  short: "w-2/5",
  medium: "w-3/5",
  long: "w-4/5",
};

/** A pulsing bar where text will be. It's decoration, so screen readers skip it. */
export function Skeleton({ width = "medium", className }: SkeletonProps) {
  return (
    <span
      aria-hidden="true"
      className={cx(
        "my-1 block h-3 animate-pulse rounded-full bg-line motion-reduce:animate-none",
        widths[width],
        className,
      )}
    />
  );
}
