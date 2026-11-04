// The Go server owns sign-in (ADR-015): the console only sends the browser
// there, and holds no token.

type Here = Pick<Location, "pathname" | "search" | "assign">;

const leaving = new WeakSet<Here>();

/**
 * Sends the browser to sign in, and back to the same path and search
 * afterwards. However many requests find the session ended, the browser
 * leaves once.
 */
export function signIn(here: Here = window.location) {
  if (leaving.has(here)) {
    return;
  }
  leaving.add(here);
  const returnTo = new URLSearchParams({ return_to: here.pathname + here.search });
  here.assign(`/auth/login?${returnTo}`);
}
