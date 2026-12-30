import { TabList, type TabListProps } from "@astryxdesign/core/TabList";

/** A side panel's tabs. */
export function PanelTabs(props: Omit<TabListProps, "className" | "edge" | "hasDivider">) {
  // The line reaches the panel's edges: out through its 24px of padding, and back in
  // by 12px less, a tab's own padding, so its text starts where the rest does.
  // When they come first, they sit 4px under the header, not the body's 24px.
  return (
    <div className="-mx-6 first:-mt-5">
      <TabList {...props} hasDivider className="px-3" />
    </div>
  );
}
