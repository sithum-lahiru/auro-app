/**
 * Whether this is the demo (`yarn demo` or `yarn demo:build`), whose data is made
 * up. What the API can't do yet works only there: in the product, a screen that
 * said Saved would claim something that didn't happen.
 */
export const isDemo = () => import.meta.env.VITE_DEMO === "true";
