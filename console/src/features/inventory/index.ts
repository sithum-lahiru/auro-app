import { lazy } from "react";

// Loaded on its own, as Access Control is, so Astryx reaches only the people who open it.
export const InventoryScreen = lazy(async () => {
  const { InventoryScreen } = await import("./containers/InventoryScreen");
  return { default: InventoryScreen };
});
export { type InventorySearch, validateInventorySearch } from "./utils/search-params";
