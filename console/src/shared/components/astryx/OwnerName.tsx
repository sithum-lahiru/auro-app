import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../services/access/access-types";
import { PersonAvatar } from "./PersonAvatar";

export type OwnerNameProps = {
  item: AccessItem;
  /** In a table, their initials stand in for the name, with a mark for the warning. */
  hasAvatar?: boolean;
};

/** Who answers for an item, with a warning when they've left. */
export function OwnerName({ item, hasAvatar = false }: OwnerNameProps) {
  const warning = item.ownerHasLeft ? "Has left. Needs a new owner" : undefined;
  if (item.owner && hasAvatar) return <PersonAvatar name={item.owner} warning={warning} />;
  return (
    <span className="flex flex-col">
      <Text>{item.owner ?? "Not set"}</Text>
      {warning ? (
        <Text type="supporting" className="text-warn-text">
          {warning}
        </Text>
      ) : null}
    </span>
  );
}
