import { lazy } from "react";

// The Overview over the demo's made-up records. The one over the API is in
// features/overview. Loaded on its own, so the product never fetches it.
export const DemoOverviewScreen = lazy(async () => {
  const { DemoOverviewScreen } = await import("./containers/DemoOverviewScreen");
  return { default: DemoOverviewScreen };
});
