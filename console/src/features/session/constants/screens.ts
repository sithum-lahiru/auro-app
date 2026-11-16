import type { Role } from "../services/session-types";

export type Screen = { href: string; label: string; roles: Role[] };

/**
 * The screens in the frame's navigation, and the roles the API lets read each.
 * A link is hidden from anyone the API would refuse; it enforces nothing.
 */
export const screens: Screen[] = [
  { href: "/decisions", label: "Decisions", roles: ["admin", "auditor"] },
  { href: "/approvals", label: "Approvals", roles: ["admin", "approver", "auditor"] },
  { href: "/evidence", label: "Evidence", roles: ["admin", "auditor"] },
];
