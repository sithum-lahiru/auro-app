import { lazy } from "react";

// Audit Trail over the demo's made-up records. The one over the API is in
// features/decisions. Loaded on its own, so the product never fetches it.
export const TrailScreen = lazy(async () => {
  const { TrailScreen } = await import("./containers/TrailScreen");
  return { default: TrailScreen };
});
export { type TrailSearch, validateTrailSearch } from "./utils/search-params";
