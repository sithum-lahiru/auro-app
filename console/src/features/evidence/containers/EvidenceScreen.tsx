import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Button } from "../../../shared/components/ui";
import { EvidencePackListSection } from "../sections/EvidencePackListSection";

/**
 * The evidence packs, with a download for each ready one. Generate privacy pack
 * is shown disabled, as the mockup has it (design.md, decision 12).
 */
export function EvidenceScreen() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Evidence"
        description="Proof for your auditors, privacy reviews and leadership."
        actions={<Button isDisabled>Generate privacy pack</Button>}
      />
      <div className="flex min-w-0 flex-col">
        <EvidencePackListSection />
      </div>
    </div>
  );
}
