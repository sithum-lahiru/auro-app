import type { ReactNode } from "react";

export type StatusSectionProps = {
  /** What's listed, for screen readers: "4 not reviewed". */
  label: string;
  /** The status tabs, in the strip above the list. */
  tabs: ReactNode;
  children: ReactNode;
};

/** A list in a white card, under a grey strip that holds its status tabs. */
export function StatusSection({ label, tabs, children }: StatusSectionProps) {
  return (
    <section aria-label={label} className="rounded-panel bg-ground">
      <div className="p-2">{tabs}</div>
      <div className="flex flex-col gap-4 rounded-panel border border-line bg-surface px-3 pt-3 pb-1">
        {children}
      </div>
    </section>
  );
}
