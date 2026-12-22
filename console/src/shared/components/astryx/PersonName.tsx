import { Avatar } from "@astryxdesign/core/Avatar";
import type { ReactNode } from "react";
import { peoplePictures } from "../../constants/people-pictures";

export type PersonNameProps = {
  name: string;
  /** What to show in place of the name, such as "You". */
  children?: ReactNode;
  size?: "normal" | "small";
};

/** A person's picture and name. A name with no picture, such as a company's, stands alone. */
export function PersonName({ name, children = name, size = "normal" }: PersonNameProps) {
  const picture = peoplePictures.get(name);
  if (!picture) return children;
  return (
    <span className="flex items-center gap-2">
      {/* The name is right beside it, so a screen reader skips the picture. */}
      <span aria-hidden="true" className="flex shrink-0">
        <Avatar src={picture} name={name} size={size === "small" ? 16 : 24} tooltip={false} />
      </span>
      <span className="min-w-0">{children}</span>
    </span>
  );
}
