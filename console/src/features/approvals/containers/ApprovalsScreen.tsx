import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { TabPanel, Tabs } from "../../../shared/components/ui";
import { oneOf } from "../../../shared/utils/search-params";
import { ApprovalInboxSection } from "../sections/ApprovalInboxSection";
import { ApprovalTabsSection } from "../sections/ApprovalTabsSection";
import { type ApprovalsSearch, ApprovalTab } from "../utils/search-params";

export type ApprovalsScreenProps = {
  search: ApprovalsSearch;
  onTabChange: (tab: ApprovalTab) => void;
  onOpen: (id: string) => void;
  onClose: () => void;
  onDecided: () => void;
};

/**
 * The approvals inbox, by tab: Waiting by default, Decided, or All. The tabs
 * sit in the page header and the list below it, so one `Tabs` holds both, and
 * each tab stays linked to its list (design.md, decision 1).
 */
export function ApprovalsScreen({
  search,
  onTabChange,
  onOpen,
  onClose,
  onDecided,
}: ApprovalsScreenProps) {
  const tab = search.tab ?? ApprovalTab.waiting;
  return (
    <Tabs
      selectedKey={tab}
      onSelectionChange={(key) => onTabChange(oneOf(ApprovalTab, key) ?? ApprovalTab.waiting)}
      className="flex flex-col gap-6"
    >
      <PageHeader
        title="Approvals"
        description="Risky actions wait here for a person."
        actions={<ApprovalTabsSection />}
      />
      <TabPanel id={tab} className="flex min-w-0 flex-col">
        <ApprovalInboxSection
          tab={tab}
          selectedId={search.approval}
          onOpen={onOpen}
          onClose={onClose}
          onDecided={onDecided}
        />
      </TabPanel>
    </Tabs>
  );
}
