import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { screenGroups } from "../constants/screens";
import { visibleGroups } from "../utils/visible-groups";
import { Sidebar } from "../views/Sidebar";

export type ScreenNavSectionProps = { currentPath: string; waiting?: number };

/**
 * The sidebar's items the signed-in person's roles can read. The root route has
 * loaded the roles, as for CurrentUserSection. With no item to show, there's no
 * navigation landmark either.
 */
export function ScreenNavSection({ currentPath, waiting }: ScreenNavSectionProps) {
  const { data: me } = useMeQuery();
  if (!me) {
    return null;
  }
  const groups = visibleGroups(screenGroups, me.roles);
  if (groups.length === 0) {
    return null;
  }
  return <Sidebar groups={groups} currentPath={currentPath} waiting={waiting} />;
}
