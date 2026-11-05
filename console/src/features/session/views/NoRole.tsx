import { EmptyState } from "../../../shared/components/layout/EmptyState";

/**
 * The denied state for a person who can sign in but has no role yet. The API
 * answers them only at /api/v1/me, so there is nothing else to show.
 */
export function NoRole() {
  return (
    <EmptyState
      title="You don't have a role in Auro yet"
      description="Signing in worked, but Auro gives access by role. Ask an administrator to give you one, then sign in again."
    />
  );
}
