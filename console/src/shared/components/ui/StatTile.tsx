import type { PropsWithChildren } from "react";
import { Card } from "./Card";
import { Text, type TextTone } from "./Text";

/**
 * One large number over its label, as the Overview's and Policies' tiles draw
 * it. The number and the label are one paragraph, so a screen reader reads them
 * together, such as "30 AI decisions today". The label is the children.
 */
export type StatTileProps = PropsWithChildren<{
  /** "—" when absent, while it loads or after a failed first load. */
  value?: number;
  tone?: TextTone;
  className?: string;
}>;

const numbers = new Intl.NumberFormat();

export function StatTile({ value, tone = "plain", className, children }: StatTileProps) {
  return (
    <Card className={className}>
      <p className="flex flex-col">
        <Text variant="number" tone={tone}>
          {value === undefined ? "—" : numbers.format(value)}
        </Text>
        {/* A label in parts, such as "Waiting for a person" and "oldest 9 min", wraps between them. */}
        <Text variant="caption" className="flex flex-wrap gap-x-2">
          {children}
        </Text>
      </p>
    </Card>
  );
}
