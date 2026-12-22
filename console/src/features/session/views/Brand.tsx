import { IconButton } from "../../../shared/components/ui";

export type BrandProps = { isCollapsed: boolean; onToggle: () => void };

const swap = "transition-[opacity,scale] duration-200 ease-out motion-reduce:transition-none";
const shownInside =
  "absolute top-0 left-1/2 -translate-x-1/2 scale-75 opacity-0 group-hover/side:scale-100 group-hover/side:opacity-100 group-has-focus-visible/side:scale-100 group-has-focus-visible/side:opacity-100";
const hiddenInside =
  "group-hover/side:scale-75 group-hover/side:opacity-0 group-has-focus-visible/side:scale-75 group-has-focus-visible/side:opacity-0";

/**
 * The top of the sidebar: Auro's monogram on its gradient, its name, and the
 * button that collapses the sidebar to its icons.
 *
 * Collapsed, the button takes the monogram's place while the mouse or the
 * keyboard is in the sidebar (`group/side`, on SessionFrame). It's there
 * unseen the rest of the time, so a tap on the monogram expands the sidebar too.
 */
export function Brand({ isCollapsed, onToggle }: BrandProps) {
  return (
    <div
      className={
        isCollapsed
          ? "relative mb-6 flex h-8 items-center justify-center"
          : "flex items-center gap-2.5 pr-1 pb-6 pl-2.5"
      }
    >
      <span
        className={`flex size-7 flex-none items-center justify-center rounded-md bg-logo text-neutral-50 ${swap} ${isCollapsed ? hiddenInside : ""}`}
      >
        <svg viewBox="89 -1 34 34" width="18" height="18" aria-hidden="true" fill="currentColor">
          <path d="M119.639 8.5686C120.06 8.94046 121.051 11.2526 121.261 11.8609C123.978 19.7225 118.882 28.4082 111.24 31.0995C107.279 32.4942 103.42 32.2637 99.6257 30.4439C98.5319 29.932 97.411 29.1406 96.4742 28.3859C100.136 29.5631 102.935 28.8573 106.235 27.2141C108.485 26.0862 110.575 24.6869 112.461 23.0543C114.367 21.4049 116.065 19.5173 117.509 17.4309C119.517 14.5501 120.272 12.0604 119.639 8.5686Z" />
          <path d="M92.6047 23.4314C92.1836 23.0595 91.1931 20.7474 90.983 20.1391C88.2654 12.2775 93.3618 3.59177 101.004 0.900452C104.964 -0.494161 108.823 -0.263652 112.618 1.55613C113.712 2.06803 114.833 2.85939 115.769 3.61413C112.108 2.43692 109.308 3.14271 106.009 4.78594C101.486 7.05325 97.6086 10.4176 94.7347 14.569C92.7271 17.4499 91.9715 19.9396 92.6047 23.4314Z" />
          <path d="M105.838 8.59653C105.903 8.71357 105.931 9.28197 105.948 9.44846C106.101 10.9383 106.246 12.5602 107.217 13.7614C108.535 15.3904 111.1 15.4498 113.001 15.641C107.663 16.0385 106.234 16.9501 105.871 22.6636C105.811 22.5933 105.816 22.34 105.809 22.2372C105.706 20.7198 105.51 18.9688 104.624 17.7113C103.546 16.1821 101.646 15.9626 99.9567 15.778C99.598 15.7389 99.2309 15.7285 98.8755 15.6688C98.8901 15.649 100.119 15.5357 100.239 15.5252C104.891 15.1212 105.489 12.8995 105.838 8.59653Z" />
        </svg>
      </span>
      <p className={isCollapsed ? "sr-only" : "flex-1 text-lg font-medium text-ink"}>Auro</p>
      <IconButton
        label={isCollapsed ? "Expand side menu" : "Collapse side menu"}
        icon={isCollapsed ? "expand" : "collapse"}
        onPress={onToggle}
        className={`${swap} ${isCollapsed ? shownInside : ""}`}
      />
    </div>
  );
}
