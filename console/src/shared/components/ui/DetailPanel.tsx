import {
  type PropsWithChildren,
  type ReactNode,
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
} from "react";
import { Button } from "./Button";
import { cx } from "./class-names";
import { Heading } from "./Heading";

/**
 * An inline split pane for the selected record, not a modal. Focus moves to the
 * heading when the panel opens and when `itemKey` changes, so a keyboard user
 * lands on the record they opened. Escape or the close button calls `onClose`.
 * With `isCloseDisabled`, the close button shows disabled, and Escape still
 * calls `onClose`, so the host decides.
 * When the panel closes with focus inside it, focus goes back to the element
 * that opened it, if that's still on the page.
 */
export type DetailPanelProps = PropsWithChildren<{
  /** Text, or text with a chip beside it. */
  title: ReactNode;
  /** The record's status, as a Chip, just before the close button. */
  badge?: ReactNode;
  itemKey: string;
  onClose: () => void;
  /** Shows Close disabled. Escape still calls onClose, and the host decides. */
  isCloseDisabled?: boolean;
  className?: string;
}>;

export function DetailPanel({
  title,
  badge,
  itemKey,
  onClose,
  isCloseDisabled,
  className,
  children,
}: DetailPanelProps) {
  const titleId = useId();
  const sectionRef = useRef<HTMLElement>(null);
  // The element that had focus outside the panel when a record opened, usually its
  // row. The body never counts: it has focus when the old heading leaves on Back.
  const openerRef = useRef<HTMLElement | null>(null);
  // Stable, so React calls it only when the heading mounts. The heading is keyed
  // by itemKey, so it remounts, and takes focus, when the record changes.
  const focusHeading = useCallback((node: HTMLHeadingElement | null) => {
    if (!node) return;
    const active = document.activeElement;
    if (
      active instanceof HTMLElement &&
      active !== document.body &&
      // The panel's own section. Its ref isn't set yet when the heading first mounts.
      !node.closest("section")?.contains(active)
    ) {
      openerRef.current = active;
    }
    node.focus();
  }, []);
  // A layout cleanup runs before the panel leaves the DOM, so it can still see
  // focus inside it. Without this, closing drops focus to the body. The opener
  // takes focus at once, so a panel that mounts in the same commit, as a keyed
  // one does on Back, finds it as its own opener and then takes focus itself.
  // React doesn't hear a focus event fired while it commits, so React Aria
  // wouldn't learn the opener has focus, and a keyboard user would get no ring.
  // So once React has finished, an opener that still has focus takes it again.
  // It blurs first, because focusing a focused element fires no event.
  useLayoutEffect(
    () => () => {
      const opener = openerRef.current;
      const section = sectionRef.current;
      if (opener?.isConnected && section?.contains(document.activeElement)) {
        opener.focus();
        queueMicrotask(() => {
          if (document.activeElement !== opener) return;
          opener.blur();
          opener.focus();
        });
      }
    },
    [],
  );
  return (
    <section
      ref={sectionRef}
      aria-labelledby={titleId}
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.stopPropagation();
          onClose();
        }
      }}
      className={cx("flex flex-col gap-3 rounded-panel border border-line bg-surface", className)}
    >
      <header className="flex items-center justify-between gap-4 px-4.5 pt-4.5">
        <Heading key={itemKey} level={2} size="lg" id={titleId} ref={focusHeading} tabIndex={-1}>
          {title}
        </Heading>
        <div className="flex flex-none items-center gap-3">
          {badge}
          <Button variant="secondary" size="sm" isDisabled={isCloseDisabled} onPress={onClose}>
            Close
          </Button>
        </div>
      </header>
      <div className="px-4.5 pb-4.5">{children}</div>
    </section>
  );
}
