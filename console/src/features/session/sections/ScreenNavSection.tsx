import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { screens } from "../constants/screens";
import { ScreenNav } from "../views/ScreenNav";

export type ScreenNavSectionProps = { currentPath: string };

/**
 * The links to the screens the signed-in person's roles can read. The root
 * route has loaded them, as for CurrentUserSection. With no screen to link,
 * there's no navigation landmark either.
 */
export function ScreenNavSection({ currentPath }: ScreenNavSectionProps) {
  const { data: me } = useMeQuery();
  if (!me) {
    return null;
  }
  const visible = screens.filter((screen) => me.roles.some((role) => screen.roles.includes(role)));
  if (visible.length === 0) {
    return null;
  }
  return <ScreenNav screens={visible} currentPath={currentPath} />;
}
