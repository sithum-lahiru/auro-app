import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { CurrentUser } from "../views/CurrentUser";

/**
 * The signed-in person in the sidebar's footer. The root route has loaded them
 * before this renders, and its error page covers a failed load, so there is no
 * loading or error branch here.
 */
export function CurrentUserSection() {
  const { data: me } = useMeQuery();
  if (!me) {
    return null;
  }
  return <CurrentUser displayName={me.displayName} roles={me.roles} />;
}
