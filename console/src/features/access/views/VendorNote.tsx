import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../../shared/services/access/access-types";

/** What Auro can't stop: a vendor's agent keeps working inside the vendor's own platform. */
export function VendorNote({ items }: { items: AccessItem[] }) {
  const platforms = new Set(
    items.filter((item) => item.kind === "vendor_agent").map((item) => item.platform),
  );
  if (platforms.size === 0) return null;
  const [platform] = platforms;
  return (
    <Text as="p" type="supporting" color="secondary">
      {items.length === 1
        ? `This controls what it reaches through Auro. It keeps working inside ${platform} until someone turns it off there.`
        : "Vendor agents keep working inside their own platform until someone turns them off there."}
    </Text>
  );
}
