import type { PropsWithChildren, ReactNode, Ref } from "react";
import { cx } from "../ui/class-names";

/**
 * A list with its detail panel beside it. The list takes the room that's left
 * and the panel keeps its width, and stays in view while the list scrolls.
 * The children are the list's column.
 */
export type ListWithPanelProps = PropsWithChildren<{
  /** The open panel. With none, the list takes the full width. */
  panel?: ReactNode;
  /**
   * For a panel rendered through a portal, as the Overview's is. The panel's
   * box then always renders, for the portal to fill, and hides while it's
   * empty. `panel` is ignored.
   */
  panelRef?: Ref<HTMLDivElement>;
  /** Layout classes for the list's column. */
  className?: string;
}>;

const box = "sticky top-8 w-96 shrink-0";

export function ListWithPanel({ panel, panelRef, className, children }: ListWithPanelProps) {
  return (
    <div className="flex items-start gap-6">
      {/* min-w-0 lets a wide table shrink, rather than push the panel off the page. */}
      <div className={cx("flex min-w-0 flex-1 flex-col", className)}>{children}</div>
      {panelRef ? (
        <div ref={panelRef} className={cx(box, "empty:hidden")} />
      ) : panel ? (
        <div className={box}>{panel}</div>
      ) : null}
    </div>
  );
}
