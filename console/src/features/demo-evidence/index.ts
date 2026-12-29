import { lazy } from "react";

// Evidence over the demo's made-up records. The list over the API is in
// features/evidence. Loaded on its own, so the product never fetches it.
export const PacksScreen = lazy(async () => {
  const { PacksScreen } = await import("./containers/PacksScreen");
  return { default: PacksScreen };
});
export { type PacksSearch, validatePacksSearch } from "./utils/search-params";
