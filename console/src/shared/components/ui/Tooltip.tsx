import type { ReactElement } from "react";
import { Tooltip as AriaTooltip, TooltipTrigger } from "react-aria-components";

/**
 * A short label beside a control that shows only an icon, on hover and on
 * keyboard focus. The control still needs a name of its own, for screen readers.
 * A disabled control never opens one.
 */
export type TooltipProps = {
  text: string;
  isDisabled?: boolean;
  /** One Button, IconButton or Link. */
  children: ReactElement;
};

export function Tooltip({ text, isDisabled, children }: TooltipProps) {
  return (
    <TooltipTrigger delay={300} closeDelay={0} isDisabled={isDisabled}>
      {children}
      <AriaTooltip
        placement="right"
        offset={8}
        className="rounded-tag bg-toast px-2 py-1 text-sm text-toast-ink shadow-(--shadow-md)"
      >
        {text}
      </AriaTooltip>
    </TooltipTrigger>
  );
}
