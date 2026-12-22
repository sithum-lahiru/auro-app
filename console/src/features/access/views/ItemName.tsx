import { AgentIcon, ServerIcon } from "../../../shared/components/astryx/icons";
import { RowName } from "../../../shared/components/astryx/RowName";
import { kindLabels } from "../constants/labels";
import type { AccessItem } from "../services/access-types";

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
