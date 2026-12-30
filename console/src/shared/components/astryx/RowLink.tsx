import { Link, type LinkProps } from "@astryxdesign/core/Link";
import { rowLinkMark } from "./row-click";

export type RowLinkProps = Pick<LinkProps, "weight" | "children"> & { onOpen: () => void };

/** What a row in a table opens. A row with one opens from anywhere on it. */
export function RowLink({ onOpen, ...link }: RowLinkProps) {
  return <Link color="primary" {...link} {...rowLinkMark} onClick={onOpen} />;
}
