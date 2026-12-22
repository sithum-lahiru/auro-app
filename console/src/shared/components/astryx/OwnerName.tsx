import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../services/access/access-types";
import { PersonName } from "./PersonName";

/** Who answers for an item, with a warning when they've left. */
export function OwnerName({ item }: { item: AccessItem }) {
  return (
    <span className="flex flex-col">
      <Text>{item.owner ? <PersonName name={item.owner} /> : "Not set"}</Text>
      {item.ownerHasLeft ? (
        <Text type="supporting" className="text-warn-text">
          Has left. Needs a new owner
        </Text>
      ) : null}
    </span>
  );
}
