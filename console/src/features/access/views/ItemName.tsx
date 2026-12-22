import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import { Text } from "@astryxdesign/core/Text";
import { kindLabels } from "../constants/labels";
import type { AccessItem } from "../services/access-types";
import { AgentIcon, ServerIcon } from "../theme/icons";

/** An item's icon, name and platform. The name opens it. */
export function ItemName({ item, onOpen }: { item: AccessItem; onOpen: (id: string) => void }) {
  return (
    <span className="flex items-center gap-3">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-accent-soft text-accent-text">
        <Icon icon={item.kind === "mcp_server" ? ServerIcon : AgentIcon} size="sm" />
      </span>
      <span className="flex min-w-0 flex-col">
        <Link color="primary" weight="medium" onClick={() => onOpen(item.id)}>
          {item.name}
        </Link>
        <Text type="supporting" color="secondary">
          {kindLabels[item.kind]}, {item.platform}
        </Text>
      </span>
    </span>
  );
}
