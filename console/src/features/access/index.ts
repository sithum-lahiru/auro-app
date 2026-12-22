import { lazy } from "react";

// Loaded on its own, so Astryx and its CSS reach only the people who open this page.
export const AccessScreen = lazy(async () => {
  const { AccessScreen } = await import("./containers/AccessScreen");
  return { default: AccessScreen };
});
export { type AccessSearch, validateAccessSearch } from "./utils/search-params";
