import { cx } from "./class-names";

export type SkeletonWidth = "short" | "medium" | "long";

export type SkeletonSize = "normal" | "large";

export type SkeletonProps = {
  /** "large" stands for a title or a tile's number. */
  size?: SkeletonSize;
  width?: SkeletonWidth;
  className?: string;
};

// Shares of the space it sits in, so it never widens a table.
const widths: Record<SkeletonWidth, string> = {
  short: "w-2/5",
  medium: "w-3/5",
  long: "w-4/5",
};

const sizes: Record<SkeletonSize, string> = { normal: "h-3", large: "h-5" };

/** A pulsing bar where text will be. It's decoration, so screen readers skip it. */
export function Skeleton({ size = "normal", width = "medium", className }: SkeletonProps) {
  return (
    <span
      aria-hidden="true"
      className={cx(
        "my-1 block animate-pulse rounded-full bg-line motion-reduce:animate-none",
        sizes[size],
        widths[width],
        className,
      )}
    />
  );
}
