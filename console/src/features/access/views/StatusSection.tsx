import type { ReactNode } from "react";

export type StatusSectionProps = {
  /** What's listed, for screen readers: "4 not reviewed". */
  label: string;
  /** The status tabs, along the top of the card. */
  tabs: ReactNode;
  children: ReactNode;
};

/** A list in a white card, with its status tabs along the top. */
export function StatusSection({ label, tabs, children }: StatusSectionProps) {
  return (
    <section aria-label={label} className="rounded-panel border border-line bg-surface">
      {tabs}
      <div className="flex flex-col gap-4 px-3 pt-3 pb-1">{children}</div>
    </section>
  );
}
