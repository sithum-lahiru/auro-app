import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import type { ComponentType } from "react";
import { RowLink } from "./RowLink";

export type RowNameProps = {
  icon: ComponentType<{ className?: string }>;
  name: string;
  /** A quieter line under the name. */
  detail?: string;
  /** Without it the name is plain text, for a row with nothing to open. */
  onOpen?: () => void;
};

/** A row's icon and name, with a detail under it. The name opens the row, if it can, and so does the rest of the row. */
export function RowName({ icon, name, detail, onOpen }: RowNameProps) {
  return (
    <span className="flex items-center gap-3">
      <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-accent-soft text-accent-text">
        <Icon icon={icon} size="sm" />
      </span>
      <span className="flex min-w-0 flex-col">
        {onOpen ? (
          <RowLink weight="medium" onOpen={onOpen}>
            {name}
          </RowLink>
        ) : (
          <Text>{name}</Text>
        )}
        {detail ? (
          <Text type="supporting" color="secondary">
            {detail}
          </Text>
        ) : null}
      </span>
    </span>
  );
}
