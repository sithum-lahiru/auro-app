import { Avatar } from "@astryxdesign/core/Avatar";
import { peoplePictures } from "../../constants/people-pictures";

export type PersonPictureProps = {
  name: string;
  /** What to call them in place of the name, such as "You". */
  label?: string;
  size?: "normal" | "small";
};

/**
 * A person's picture, for a table. Their name shows on hover, and a screen reader
 * reads it. A name with no picture, such as a company's, shows as words.
 */
export function PersonPicture({ name, label = name, size = "normal" }: PersonPictureProps) {
  const picture = peoplePictures.get(name);
  if (!picture) return label;
  return (
    // Flex, so it sits in the middle of its row and not on the text's baseline.
    <span className="flex">
      <Avatar src={picture} name={label} size={size === "small" ? 20 : 28} />
    </span>
  );
}
