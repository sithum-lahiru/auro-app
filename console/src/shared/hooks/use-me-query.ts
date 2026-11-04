import { getGetMeQueryOptions, useGetMe } from "../api/client";

/**
 * The signed-in person's query. The root route ensures it before any screen
 * renders, and revalidates it on each navigation, so an ended session is
 * noticed there.
 */
export function meQueryOptions() {
  return getGetMeQueryOptions();
}

/** The signed-in person: their display name and roles. */
export function useMeQuery() {
  return useGetMe({ query: { select: (response) => response.data } });
}
