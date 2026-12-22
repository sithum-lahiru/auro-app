import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { CurrentUser } from "../views/CurrentUser";

export type CurrentUserSectionProps = { isCollapsed?: boolean };

/**
 * The signed-in person in the sidebar's footer. The root route has loaded them
 * before this renders, and its error page covers a failed load, so there is no
 * loading or error branch here.
 */
export function CurrentUserSection({ isCollapsed }: CurrentUserSectionProps) {
  const { data: me } = useMeQuery();
  if (!me) {
    return null;
  }
  return <CurrentUser displayName={me.displayName} isCollapsed={isCollapsed} />;
}
