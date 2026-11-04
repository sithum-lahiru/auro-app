import type { PropsWithChildren } from "react";
import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { NoRole } from "../views/NoRole";

export type AccessSectionProps = PropsWithChildren;

/**
 * Shows the screen, or the denied state to a person with no role. This hides
 * what the API would refuse anyway; it enforces nothing.
 */
export function AccessSection(props: AccessSectionProps) {
  const { data: me } = useMeQuery();
  if (!me) {
    return null;
  }
  return me.roles.length > 0 ? props.children : <NoRole />;
}
