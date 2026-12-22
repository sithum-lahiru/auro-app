import { lazy } from "react";

// Loaded on its own, so Astryx and its CSS reach only the people who open a page that uses it.
export const PoliciesScreen = lazy(async () => {
  const { PoliciesScreen } = await import("./containers/PoliciesScreen");
  return { default: PoliciesScreen };
});
export { type PoliciesSearch, validatePoliciesSearch } from "./utils/search-params";
