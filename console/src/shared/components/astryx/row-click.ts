import type { TablePlugin } from "@astryxdesign/core/Table";
import type { MouseEvent } from "react";
import { cx } from "../ui/class-names";

/** Presses the row's name for a click elsewhere in the row, so focus returns to it when the panel closes. */
function pressName(event: MouseEvent<HTMLTableRowElement>) {
  // The name, and anything else that can be pressed, answers for itself.
  if (event.target instanceof Element && event.target.closest("a, button, input, label")) return;
  // Dragging over the words to copy them isn't a click on the row.
  if (window.getSelection()?.toString()) return;
  const name = event.currentTarget.querySelector("button");
  name?.focus();
  name?.click();
}

/**
 * Makes a table's whole row open what its name opens. It only helps the mouse:
 * for a keyboard or a screen reader, the name is still the row's one button.
 */
export const rowClick = {
  rowModel: "flat",
  transformBodyRow: (props) => ({
    ...props,
    htmlProps: {
      ...props.htmlProps,
      className: cx(props.htmlProps.className, "cursor-pointer"),
      onClick: pressName,
    },
  }),
} satisfies TablePlugin;
