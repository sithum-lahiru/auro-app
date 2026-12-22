import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../services/access/access-types";
import { PersonPicture } from "./PersonPicture";

export type OwnerNameProps = {
  item: AccessItem;
  /** In a table, a picture stands in for the name. */
  hasPicture?: boolean;
};

/** Who answers for an item, with a warning when they've left. */
export function OwnerName({ item, hasPicture = false }: OwnerNameProps) {
  return (
    <span className="flex flex-col gap-1">
      {item.owner && hasPicture ? (
        <PersonPicture name={item.owner} />
      ) : (
        <Text>{item.owner ?? "Not set"}</Text>
      )}
      {item.ownerHasLeft ? (
        <Text type="supporting" className="text-warn-text">
          Has left. Needs a new owner
        </Text>
      ) : null}
    </span>
  );
}
