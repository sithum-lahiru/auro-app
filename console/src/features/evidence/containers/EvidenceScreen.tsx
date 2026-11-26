import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { EvidencePackListSection } from "../sections/EvidencePackListSection";

/** The evidence packs, with a download for each ready one. */
export function EvidenceScreen() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title="Evidence" />
      <div className="flex min-w-0 flex-col">
        <EvidencePackListSection />
      </div>
    </div>
  );
}
