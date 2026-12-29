import type { ReactNode } from "react";
import {
  Tab as AriaTab,
  TabList as AriaTabList,
  TabPanel as AriaTabPanel,
  Tabs as AriaTabs,
} from "react-aria-components";
import { cx } from "./class-names";

/**
 * Views of one thing, such as an inbox by status. The caller holds the
 * selected key, from the URL, and `Tabs` only reports a change. A `TabList`
 * and a `TabPanel` can sit anywhere inside one `Tabs`, such as the list in a
 * page header and the panel below it, and stay linked.
 */
export type TabsProps = {
  selectedKey: string;
  onSelectionChange: (key: string) => void;
  children: ReactNode;
  className?: string;
};

export function Tabs({ selectedKey, onSelectionChange, children, className }: TabsProps) {
  return (
    <AriaTabs
      selectedKey={selectedKey}
      onSelectionChange={(key) => onSelectionChange(String(key))}
      className={className}
    >
      {children}
    </AriaTabs>
  );
}

export type TabListProps = {
  "aria-label": string;
  children: ReactNode;
  className?: string;
};

/**
 * The mockup's segmented control: a track, with the selected tab raised on it.
 * The track is the mockup's hairline grey, because `surface-2` is the page's own
 * ground in light mode, and the track would vanish on it.
 */
export function TabList({ "aria-label": label, children, className }: TabListProps) {
  return (
    <AriaTabList
      aria-label={label}
      className={cx("inline-flex gap-0.5 rounded-md bg-surface-2 p-0.5", className)}
    >
      {children}
    </AriaTabList>
  );
}

export type TabProps = {
  id: string;
  /** When the text alone reads badly to a screen reader, such as a count: "Waiting, 2". */
  "aria-label"?: string;
  children: ReactNode;
  className?: string;
};

// The selected tab is told by its raised surface and heavier weight, not by colour alone.
const tab =
  "cursor-pointer rounded-tag border border-transparent px-3 py-1.5 text-sm font-medium text-ink-muted outline-none data-hovered:text-ink data-selected:border-line data-selected:bg-surface data-selected:font-semibold data-selected:text-ink data-selected:shadow-(--shadow-sm) data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas";

export function Tab({ id, "aria-label": label, children, className }: TabProps) {
  return (
    <AriaTab id={id} aria-label={label} className={cx(tab, className)}>
      {children}
    </AriaTab>
  );
}

/**
 * The content for the tab whose key is `id`, shown only while that tab is
 * selected. One panel can serve every tab when each is a view of the same
 * thing: give it the selected key.
 */
export type TabPanelProps = {
  id: string;
  children: ReactNode;
  className?: string;
};

export function TabPanel({ id, children, className }: TabPanelProps) {
  return (
    <AriaTabPanel
      id={id}
      className={cx(
        "outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas",
        className,
      )}
    >
      {children}
    </AriaTabPanel>
  );
}
