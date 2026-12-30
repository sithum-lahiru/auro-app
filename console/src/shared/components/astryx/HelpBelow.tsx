import { Text } from "@astryxdesign/core/Text";
import { type ReactNode, useId } from "react";

export type HelpBelowProps = {
  help: string;
  /** The box. It takes the id as its `aria-describedby`, so the help is read with it. */
  children: (helpId: string) => ReactNode;
};

/** A line of help under a box. Astryx's own `description` goes above it. */
export function HelpBelow({ help, children }: HelpBelowProps) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      {children(id)}
      <Text id={id} as="p" type="supporting" color="secondary">
        {help}
      </Text>
    </div>
  );
}
