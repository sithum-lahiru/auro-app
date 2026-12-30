import type { TablePlugin } from "@astryxdesign/core/Table";
import type { MouseEvent } from "react";
import { cx } from "../ui/class-names";

/** Marks the link that a click elsewhere in its row presses. `RowLink` sets it. */
export const rowLinkMark = { "data-row-link": "" };

/** Presses the row's link for a click elsewhere in the row, so focus returns to it when the panel closes. */
function pressLink(event: MouseEvent<HTMLTableRowElement>) {
  const { currentTarget: row, target } = event;
  // React also passes on a click in a menu or tooltip that the row opened outside itself.
  if (!(target instanceof Element) || !row.contains(target)) return;
  // The link, and anything else that can be pressed, answers for itself.
  if (target.closest("a, button, input, label, [role=button]")) return;
  // A near miss on a tick box isn't a click on the row.
  if (target.closest("td")?.querySelector("input[type=checkbox]")) return;
  // Dragging over the words to copy them isn't either.
  if (window.getSelection()?.toString()) return;
  const link = row.querySelector<HTMLElement>("[data-row-link]");
  link?.focus();
  link?.click();
}

// Only a row that opens something looks like it does. The second colour is for pinned columns.
const look = cx(
  "has-data-row-link:cursor-pointer [&_td:has(input[type=checkbox])]:cursor-default",
  "has-data-row-link:hover:bg-(--color-overlay-hover)",
  "has-data-row-link:hover:[--table-row-overlay:var(--color-overlay-hover)]",
);

/**
 * Makes a table's whole row open what its link opens. It only helps the mouse:
 * for a keyboard or a screen reader, the link is still what opens the row.
 */
export const rowClick = {
  rowModel: "flat",
  transformBodyRow: (props) => ({
    ...props,
    htmlProps: {
      ...props.htmlProps,
      className: cx(props.htmlProps.className, look),
      onClick: pressLink,
    },
  }),
} satisfies TablePlugin;
