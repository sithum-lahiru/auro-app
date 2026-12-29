/** Asks the demo's own server to switch a library policy on. Not part of the API. */
export async function addPolicyInDemo(key: string) {
  const response = await fetch(`/api/demo/policies/${encodeURIComponent(key)}/add`, {
    method: "POST",
  });
  if (!response.ok) throw new Error(`The demo answered ${response.status}.`);
}
