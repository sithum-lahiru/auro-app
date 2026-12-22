import type { ScreenIconName } from "../../../shared/components/ui";
import type { Role } from "../services/session-types";

/**
 * A sidebar item. With an `href` it's a live link; without one it's disabled.
 * `showsWaiting` puts the number of
 * approvals waiting beside it, the same number as the Overview's tile.
 */
export type Screen = {
  label: string;
  icon: ScreenIconName;
  roles: Role[];
  href?: string;
  showsWaiting?: true;
};

// The roles that read everything the console shows.
const readers: Role[] = ["admin", "auditor"];

/**
 * The sidebar's items, in the prototype's order, and the roles that
 * see each. An item is hidden from anyone the API would refuse; it enforces
 * nothing. /approvals, /rules and /microsoft open by address, but aren't listed
 * here.
 */
export const screens: Screen[] = [
  { label: "Overview", icon: "overview", href: "/overview", roles: readers },
  {
    label: "Access control",
    icon: "access",
    href: "/access",
    roles: ["admin", "approver", "auditor"],
    showsWaiting: true,
  },
  { label: "Audit trail", icon: "audit-trail", href: "/decisions", roles: readers },
  { label: "Policies", icon: "policies", href: "/policies", roles: readers },
  { label: "Inventory", icon: "inventory", href: "/agents", roles: readers },
  { label: "Evidence", icon: "evidence", href: "/evidence", roles: readers },
];
