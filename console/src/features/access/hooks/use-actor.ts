import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { canChangeAccess } from "../services/access-rules";
import type { Actor } from "../services/access-types";

/** The signed-in person, and whether to offer them changes. It only hides; the service refuses. */
export function useActor(): { actor: Actor; canChange: boolean } {
  const { data: me } = useMeQuery();
  const actor = { name: me?.displayName ?? "", roles: me?.roles ?? [] };
  return { actor, canChange: canChangeAccess(actor.roles) };
}
