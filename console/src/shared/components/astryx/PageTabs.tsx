import { Tab, TabList } from "@astryxdesign/core/TabList";
import type { ReactNode } from "react";

export type PageTab<T extends string> = {
  value: T;
  label: string;
  /** How many the tab lists. */
  count?: number;
  /** What follows the label, when it isn't a count. */
  endContent?: ReactNode;
};

export type PageTabsProps<T extends string> = {
  /** What the tabs are, for screen readers, when the page title doesn't say. */
  label?: string;
  tabs: PageTab<T>[];
  value: T;
  onChange: (value: T) => void;
};

/** A page's tabs, under its title. */
export function PageTabs<T extends string>({ label, tabs, value, onChange }: PageTabsProps<T>) {
  // The line reaches the panel's edges: out through SessionFrame's padding, and
  // back in by 12px less, a tab's own padding, so its text starts under the title's.
  return (
    <div className="-mx-8 xl:-mx-12">
      <TabList
        aria-label={label}
        className="px-5 xl:px-9"
        value={value}
        hasDivider
        onChange={(next) => {
          const tab = tabs.find((one) => one.value === next);
          if (tab) onChange(tab.value);
        }}
      >
        {tabs.map(({ count, endContent, ...tab }) => (
          <Tab
            key={tab.value}
            {...tab}
            endContent={
              count === undefined ? (
                endContent
              ) : (
                <span className="text-sm font-medium">{count.toLocaleString("en")}</span>
              )
            }
          />
        ))}
      </TabList>
    </div>
  );
}
