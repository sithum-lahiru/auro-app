import type { PropsWithChildren, ReactNode } from "react";

/** A line in one of the Overview's cards, with something at its right. */
export function CardRow({ aside, children }: PropsWithChildren<{ aside?: ReactNode }>) {
  return (
    <li className="flex items-center gap-3 border-b border-hairline py-2.5 first:pt-0 last:border-b-0 last:pb-0">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">{children}</div>
      {aside ? <div className="shrink-0">{aside}</div> : null}
    </li>
  );
}
