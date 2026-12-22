/**
 * Whether this is the demo (`yarn demo` or `yarn demo:build`), whose data is made
 * up. The API has no way to add a policy, so only the demo offers it: in the
 * product, a card that said Added would claim a policy is on when it isn't.
 */
export const isDemo = () => import.meta.env.VITE_DEMO === "true";

/** Asks the demo's own server to switch a library policy on. Not part of the API. */
export async function addPolicyInDemo(key: string) {
  const response = await fetch(`/api/demo/policies/${encodeURIComponent(key)}/add`, {
    method: "POST",
  });
  if (!response.ok) throw new Error(`The demo answered ${response.status}.`);
}
