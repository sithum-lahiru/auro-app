import { useWaitingTabCountQuery } from "../hooks/use-waiting-tab-count-query";
import { ApprovalTabs } from "../views/ApprovalTabs";

/**
 * The inbox's tabs, with the count on Waiting. The count is a hint, as the
 * sidebar's is: while it loads, or when it fails, Waiting shows no count and
 * no error, and the inbox below shows its own (design.md, decision 3).
 */
export function ApprovalTabsSection() {
  const { data: waiting } = useWaitingTabCountQuery();
  return <ApprovalTabs waiting={waiting} />;
}
