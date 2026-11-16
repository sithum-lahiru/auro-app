import type { ChipTone } from "../../../shared/components/ui";
import type { EvidencePackStatus } from "../services/evidence-types";

export const packStatusLabels: Record<EvidencePackStatus, { label: string; tone: ChipTone }> = {
  queued: { label: "Queued", tone: "neutral" },
  generating: { label: "Generating", tone: "neutral" },
  ready: { label: "Ready", tone: "success" },
  failed: { label: "Failed", tone: "danger" },
};
