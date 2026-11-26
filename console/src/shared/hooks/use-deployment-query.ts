import { useGetDeployment } from "../api/client";

/**
 * What this deployment calls itself. Any session can read it, and AURO-39's
 * Overview reads it too, so it lives here. A failure isn't retried: every
 * reader leaves the name out instead.
 */
export function useDeploymentQuery() {
  return useGetDeployment({ query: { retry: false, select: (response) => response.data } });
}
