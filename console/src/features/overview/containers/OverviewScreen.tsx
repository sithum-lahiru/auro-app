import { useRef, useState } from "react";
import { ActivePoliciesSection } from "../sections/ActivePoliciesSection";
import { LatestEvidenceSection } from "../sections/LatestEvidenceSection";
import { OverviewHeaderSection } from "../sections/OverviewHeaderSection";
import { PendingBannerSection } from "../sections/PendingBannerSection";
import { RecentDecisionsSection } from "../sections/RecentDecisionsSection";
import { SummaryTilesSection } from "../sections/SummaryTilesSection";

export type OverviewScreenProps = {
  /** The approval open in the panel, from the URL. */
  selectedApproval?: string;
  onOpen: (id: string) => void;
  onClose: () => void;
  onDecided: () => void;
};

/**
 * The day at a glance, for an admin or auditor, in the mockup's grid: the
 * tiles, the oldest pending approval, then recent decisions beside the
 * policies and the evidence. An open approval's panel sits beside it all, and
 * sticks to the top, as on /approvals.
 */
export function OverviewScreen({
  selectedApproval,
  onOpen,
  onClose,
  onDecided,
}: OverviewScreenProps) {
  const headingRef = useRef<HTMLHeadingElement>(null);
  // State, not a ref, so the banner's Section renders again once the slot is there.
  const [panelSlot, setPanelSlot] = useState<HTMLDivElement | null>(null);
  return (
    <div className="flex items-start gap-6">
      {/* The cards' grid follows this column's width, not the window's, so it
          stacks when the panel takes room beside it. */}
      <div className="@container flex min-w-0 flex-1 flex-col gap-6">
        <OverviewHeaderSection titleRef={headingRef} />
        <SummaryTilesSection />
        <PendingBannerSection
          selectedId={selectedApproval}
          onOpen={onOpen}
          onClose={onClose}
          onDecided={onDecided}
          panelSlot={panelSlot}
          headingRef={headingRef}
        />
        <div className="grid gap-3.5 @4xl:grid-cols-[1.45fr_1fr]">
          <RecentDecisionsSection />
          <div className="flex min-w-0 flex-col gap-3.5">
            <ActivePoliciesSection />
            <LatestEvidenceSection />
          </div>
        </div>
      </div>
      <div ref={setPanelSlot} className="sticky top-8 w-96 shrink-0 empty:hidden" />
    </div>
  );
}
