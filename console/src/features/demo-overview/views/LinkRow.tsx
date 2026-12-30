import type { PropsWithChildren, ReactNode } from "react";
import { RouterLink } from "../../../shared/components/ui";
import { LeadChevron } from "./LeadChevron";

export type LinkRowProps = PropsWithChildren<{
  href: string;
  /** Before the chevron, such as a status. */
  aside?: ReactNode;
}>;

/** A line in one of the Overview's cards. All of it is the link. */
export function LinkRow({ href, aside, children }: LinkRowProps) {
  return (
    <li className="group/item border-b border-hairline last:border-b-0">
      <RouterLink
        href={href}
        className="group/lead flex items-center gap-3 rounded-sm py-2.5 outline-none group-first/item:pt-0 group-last/item:pb-0 focus-visible:ring-2 focus-visible:ring-focus focus-visible:ring-offset-2"
      >
        <span className="flex min-w-0 flex-1 flex-col">{children}</span>
        {aside}
        <LeadChevron />
      </RouterLink>
    </li>
  );
}
