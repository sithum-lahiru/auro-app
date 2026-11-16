import { EvidencePackListSection } from "../sections/EvidencePackListSection";

/** The evidence packs, with a download for each ready one. */
export function EvidenceScreen() {
  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-xl font-semibold text-ink">Evidence</h1>
      <div className="flex min-w-0 flex-col">
        <EvidencePackListSection />
      </div>
    </div>
  );
}
