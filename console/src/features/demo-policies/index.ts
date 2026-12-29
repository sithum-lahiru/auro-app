import { lazy } from "react";

// Policies that can be written, over the demo's made-up records. The page over the
// API is in features/policies. Loaded on its own, so the product never fetches it.
export const PolicyScreen = lazy(async () => {
  const { PolicyScreen } = await import("./containers/PolicyScreen");
  return { default: PolicyScreen };
});
export { type PolicySearch, validatePolicySearch } from "./utils/search-params";
