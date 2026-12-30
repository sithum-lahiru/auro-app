import { Tooltip } from "@astryxdesign/core/Tooltip";
import { initials, isVendorId } from "../../utils/initials";
import { AgentIcon, CautionIcon } from "./icons";

export type PersonAvatarProps = {
  name: string;
  /** What to call them in place of the name, such as "You". */
  label?: string;
  /** Something wrong with them, such as having left. It marks the avatar, and shows on hover. */
  warning?: string;
  /** More about them, such as the agent they used. It shows on hover, under the name. */
  detail?: string;
  /** It's an agent working on its own, so it has an icon and no initials. */
  isAgent?: boolean;
};

/**
 * A person's two initials, for a table, in the size and shape of a row's icon. The API sends
 * no pictures. Their name shows on hover, and a screen reader reads it.
 */
export function PersonAvatar({ name, label = name, warning, detail, isAgent }: PersonAvatarProps) {
  const said = warning ? `${label}. ${warning}` : label;
  const text = detail ? `${said}, ${detail}` : said;
  return (
    // Flex, so it sits in the middle of its row and not on the text's baseline.
    <span className="flex">
      {/* Around the mark too, since part of it is outside the avatar. */}
      <Tooltip
        content={
          detail ? (
            <span className="flex flex-col">
              <span className="font-semibold">{said}</span>
              <span className="font-normal">{detail}</span>
            </span>
          ) : (
            text
          )
        }
      >
        <span role="img" aria-label={text} className="relative flex">
          <InitialsTile name={name} isAgent={isAgent} />
          {warning ? (
            <span className="absolute -top-1 -right-1 rounded-full bg-surface p-px text-warn-mark">
              <CautionIcon className="size-3" />
            </span>
          ) : null}
        </span>
      </Tooltip>
    </span>
  );
}

/**
 * The initials alone, for beside a name that's already in words. An ID in place of a name
 * gets a #, and an agent gets an icon.
 */
export function InitialsTile({ name, isAgent }: { name: string; isAgent?: boolean }) {
  const letters = isVendorId(name) ? "#" : initials(name);
  return (
    <span
      aria-hidden="true"
      className="flex size-8 shrink-0 items-center justify-center rounded-md bg-surface-2 text-sm font-medium text-accent-text ring-surface hover:ring-2 in-[tr:hover]:ring-2"
    >
      {isAgent ? <AgentIcon className="size-4" /> : letters}
    </span>
  );
}
