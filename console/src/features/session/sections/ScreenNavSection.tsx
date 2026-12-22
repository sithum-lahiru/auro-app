import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { screens } from "../constants/screens";
import { useWaitingCountQuery } from "../hooks/use-waiting-count-query";
import type { Role } from "../services/session-types";
import { visibleScreens } from "../utils/visible-screens";
import { Sidebar } from "../views/Sidebar";

export type ScreenNavSectionProps = { currentPath: string; isCollapsed?: boolean };

// The roles `/summary` answers. An approver would get a 403, so is never asked.
const countReaders: Role[] = ["admin", "auditor"];

/**
 * The sidebar's items the signed-in person's roles can read, and the waiting
 * count for a role that can read the summary. The root route has loaded the
 * roles, as for CurrentUserSection. With no item to show, there's no
 * navigation landmark either. A failed count shows no count and no error,
 * because the sidebar isn't the place for one.
 */
export function ScreenNavSection({ currentPath, isCollapsed }: ScreenNavSectionProps) {
  const { data: me } = useMeQuery();
  const canCount = me?.roles.some((role) => countReaders.includes(role)) ?? false;
  const { data: waiting } = useWaitingCountQuery(canCount);
  if (!me) {
    return null;
  }
  const visible = visibleScreens(screens, me.roles);
  if (visible.length === 0) {
    return null;
  }
  return (
    <Sidebar
      screens={visible}
      currentPath={currentPath}
      waiting={waiting}
      isCollapsed={isCollapsed}
    />
  );
}
