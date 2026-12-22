import { type PropsWithChildren, useId } from "react";
import { Heading } from "../../../shared/components/ui";
import { StatusIcon, type StatusTone } from "./StatusMark";

export type StatusSectionProps = PropsWithChildren<{ tone: StatusTone; title: string }>;

const tints: Record<StatusTone, string> = {
  waiting: "bg-warn-soft",
  allowed: "bg-positive-soft",
  refused: "bg-danger-soft",
  over: "bg-surface-2",
};

/** A list under a strip tinted for its status, which says how many are in it. */
export function StatusSection({ tone, title, children }: StatusSectionProps) {
  const titleId = useId();
  return (
    <section aria-labelledby={titleId} className={`rounded-panel ${tints[tone]}`}>
      <div className="flex items-center gap-2 px-4 py-2.5">
        <StatusIcon tone={tone} />
        <Heading level={2} size="base" id={titleId}>
          {title}
        </Heading>
      </div>
      <div className="flex flex-col gap-4 rounded-panel border border-line bg-surface px-3 pt-3 pb-1">
        {children}
      </div>
    </section>
  );
}
