import type { Screen } from "../constants/screens";
import type { Role } from "../services/session-types";

/** The items a session's roles can read, in order. */
export function visibleScreens(screens: Screen[], roles: Role[]): Screen[] {
  return screens.filter((screen) => roles.some((role) => screen.roles.includes(role)));
}
