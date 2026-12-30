import {
  AccessIcon,
  DocumentIcon,
  EvidenceIcon,
  ModelIcon,
  PolicyIcon,
  ServerIcon,
} from "../../../shared/components/astryx/icons";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";

/** The icon of what an action was done to, as the page that lists it has. */
export function actionIcon({ result, link, did, on, entry }: TrailRecord) {
  if (result === "changed") {
    if (link?.to === "policy") return PolicyIcon;
    // A failed pack has no link.
    return /evidence pack/.test(did) ? EvidenceIcon : AccessIcon;
  }
  if (!on) return ModelIcon;
  // Tools go through the gateway. The other ways in report the documents a vendor's agent read.
  return entry === "gateway" ? ServerIcon : DocumentIcon;
}
