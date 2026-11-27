import { Tab, TabList } from "../../../shared/components/ui";
import { ApprovalTab } from "../utils/search-params";

export type ApprovalTabsProps = {
  /** How many are waiting, such as "2" or "200+". Absent while it loads, or when it fails. */
  waiting?: string;
};

/** The inbox's tabs, in the page header. They sit inside the screen's `Tabs`. */
export function ApprovalTabs({ waiting }: ApprovalTabsProps) {
  return (
    <TabList aria-label="Approvals">
      <Tab id={ApprovalTab.waiting} aria-label={waiting ? `Waiting, ${waiting}` : undefined}>
        Waiting{waiting ? <span className="ml-1.5 tabular-nums">{waiting}</span> : null}
      </Tab>
      <Tab id={ApprovalTab.decided}>Decided</Tab>
      <Tab id={ApprovalTab.all}>All</Tab>
    </TabList>
  );
}
