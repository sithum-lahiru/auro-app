import type { PanelNotice } from "../../../shared/components/astryx/PanelLayout";
import type { AccessItem } from "../../../shared/services/access/access-types";

/** What Auro can't stop: a vendor's agent keeps working inside the vendor's own platform. */
export function vendorNotice(items: AccessItem[]): PanelNotice | undefined {
  const vendorAgent = items.find((item) => item.kind === "vendor_agent");
  if (!vendorAgent) return undefined;
  return items.length === 1
    ? {
        status: "info",
        title: `It keeps working inside ${vendorAgent.platform} until someone turns it off there.`,
        description: "Access Control covers what it reaches through Auro.",
      }
    : {
        status: "info",
        title:
          "Vendor agents keep working inside their own platform until someone turns them off there.",
      };
}
