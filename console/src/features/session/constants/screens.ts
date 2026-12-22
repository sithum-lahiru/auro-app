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

export type ScreenGroup = { label: string; screens: Screen[] };

// The roles that read everything the console shows.
const readers: Role[] = ["admin", "auditor"];

/**
 * The sidebar's groups and items, in the prototype's order, and the roles that
 * see each. An item is hidden from anyone the API would refuse; it enforces
 * nothing. Audit trail and Evidence are set aside for now, so they show but have
 * no `href`. They, /approvals, /rules and /microsoft still open by address, but the
 * last three aren't listed here.
 */
export const screenGroups: ScreenGroup[] = [
  {
    label: "Platform",
    screens: [
      { label: "Overview", icon: "overview", href: "/overview", roles: readers },
      {
        label: "Access control",
        icon: "approvals",
        href: "/access",
        roles: ["admin", "approver", "auditor"],
        showsWaiting: true,
      },
      { label: "Audit trail", icon: "audit-trail", roles: readers },
    ],
  },
  {
    label: "Govern",
    screens: [{ label: "Policies", icon: "policies", href: "/policies", roles: readers }],
  },
  {
    label: "Catalogue",
    screens: [{ label: "Inventory", icon: "agents", href: "/agents", roles: readers }],
  },
  {
    label: "Spend and proof",
    screens: [{ label: "Evidence", icon: "evidence", roles: readers }],
  },
];
