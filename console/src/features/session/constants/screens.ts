import type { ScreenIconName } from "../../../shared/components/ui";
import type { Role } from "../services/session-types";

/**
 * A sidebar item. With an `href` it's a live link; without one it's disabled.
 * `showsWaiting` puts the waiting approvals count beside it.
 */
export type Screen = {
  label: string;
  icon: ScreenIconName;
  roles: Role[];
  href?: string;
  showsWaiting?: true;
};

export type ScreenGroup = { label: string; screens: Screen[] };

// The roles that read everything the console shows. A disabled item takes
// these, so an approver-only session still sees just Approvals.
const readers: Role[] = ["admin", "auditor"];

/**
 * The sidebar's groups and items, in the mockup's order, and the roles the API
 * lets read each. An item is hidden from anyone the API would refuse; it
 * enforces nothing. A screen's ticket enables its item by giving it an `href`.
 */
export const screenGroups: ScreenGroup[] = [
  {
    label: "Platform",
    screens: [
      { label: "Overview", icon: "overview", href: "/overview", roles: readers },
      { label: "Insights", icon: "insights", roles: readers },
      {
        label: "Approvals",
        icon: "approvals",
        href: "/approvals",
        roles: ["admin", "approver", "auditor"],
        showsWaiting: true,
      },
      {
        label: "Access control",
        icon: "access",
        href: "/access",
        roles: ["admin", "approver", "auditor"],
      },
      { label: "Requests", icon: "requests", roles: readers },
      { label: "Audit trail", icon: "audit-trail", href: "/decisions", roles: readers },
      { label: "Assist", icon: "assist", roles: readers },
    ],
  },
  {
    label: "Govern",
    screens: [
      { label: "Policies", icon: "policies", href: "/policies", roles: readers },
      { label: "Rules", icon: "rules", href: "/rules", roles: readers },
      { label: "Models", icon: "models", roles: readers },
    ],
  },
  {
    label: "Catalogue",
    screens: [
      { label: "Catalogue", icon: "catalogue", roles: readers },
      { label: "Agents and MCP", icon: "agents", href: "/agents", roles: readers },
      { label: "Microsoft", icon: "microsoft", href: "/microsoft", roles: readers },
      { label: "Vendor drift", icon: "vendor-drift", roles: readers },
    ],
  },
  {
    label: "Spend and proof",
    screens: [
      { label: "Costs and keys", icon: "costs", roles: readers },
      { label: "Evidence", icon: "evidence", href: "/evidence", roles: readers },
    ],
  },
];
