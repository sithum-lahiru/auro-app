import { kindLabels } from "../../constants/access-labels";
import type { AccessItem } from "../../services/access/access-types";
import { AgentIcon, ServerIcon } from "./icons";
import { RowName } from "./RowName";

/** An item's icon, name and platform. The name opens it. */
export function ItemName({ item, onOpen }: { item: AccessItem; onOpen: (id: string) => void }) {
  return (
    <RowName
      icon={item.kind === "mcp_server" ? ServerIcon : AgentIcon}
      name={item.name}
      detail={`${kindLabels[item.kind]}, ${item.platform}`}
      onOpen={() => onOpen(item.id)}
    />
  );
}
