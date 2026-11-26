import type { ScreenGroup } from "../constants/screens";
import type { Role } from "../services/session-types";

/**
 * The groups and items a session's roles can read, in order. A group with no
 * item left is dropped, so its heading doesn't stand alone.
 */
export function visibleGroups(groups: ScreenGroup[], roles: Role[]): ScreenGroup[] {
  return groups
    .map((group) => ({
      ...group,
      screens: group.screens.filter((screen) => roles.some((role) => screen.roles.includes(role))),
    }))
    .filter((group) => group.screens.length > 0);
}
