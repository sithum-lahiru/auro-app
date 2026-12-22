import { Avatar } from "@astryxdesign/core/Avatar";
import { Tooltip } from "@astryxdesign/core/Tooltip";
import { peoplePictures } from "../../constants/people-pictures";
import { CautionIcon } from "./icons";

export type PersonPictureProps = {
  name: string;
  /** What to call them in place of the name, such as "You". */
  label?: string;
  /** Something wrong with them, such as having left. It marks the picture, and shows on hover. */
  warning?: string;
  size?: "normal" | "small";
};

/**
 * A person's picture, for a table. Their name shows on hover, and a screen reader
 * reads it. A name with no picture, such as a company's, shows as words.
 */
export function PersonPicture({
  name,
  label = name,
  warning,
  size = "normal",
}: PersonPictureProps) {
  const picture = peoplePictures.get(name);
  if (!picture) {
    if (!warning) return label;
    return (
      <span className="flex flex-col">
        {label}
        <span className="text-sm text-warn-text">{warning}</span>
      </span>
    );
  }
  const text = warning ? `${label}. ${warning}` : label;
  return (
    // Flex, so it sits in the middle of its row and not on the text's baseline.
    <span className="flex">
      {/* Around the mark too, since part of it is outside the picture's circle. */}
      <Tooltip content={text}>
        <span className="relative flex">
          <Avatar
            src={picture}
            name={name}
            alt={text}
            size={size === "small" ? 20 : 28}
            tooltip={false}
          />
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
