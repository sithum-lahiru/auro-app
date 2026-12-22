import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import { Text } from "@astryxdesign/core/Text";
import type { ComponentType } from "react";

export type RowNameProps = {
  icon: ComponentType<{ className?: string }>;
  name: string;
  /** A quieter line under the name. */
  detail?: string;
  onOpen: () => void;
};

/** A row's icon and name, with a detail under it. The name opens the row. */
export function RowName({ icon, name, detail, onOpen }: RowNameProps) {
  return (
    <span className="flex items-center gap-3">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-accent-soft text-accent-text">
        <Icon icon={icon} size="sm" />
      </span>
      <span className="flex min-w-0 flex-col">
        <Link color="primary" weight="medium" onClick={onOpen}>
          {name}
        </Link>
        {detail ? (
          <Text type="supporting" color="secondary">
            {detail}
          </Text>
        ) : null}
      </span>
    </span>
  );
}
