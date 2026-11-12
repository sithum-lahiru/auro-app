/**
 * What a Section shows when a write answers 401. The page stays, with what the
 * person typed, and the link signs them in again in another tab, so they can
 * come back and try again.
 */
export function SessionEnded() {
  return (
    <p role="alert" className="text-sm text-danger-text">
      Your session ended, so this wasn't saved.{" "}
      <a href="/auth/login" target="_blank" rel="noopener" className="underline">
        Sign in again
      </a>{" "}
      in a new tab, then try again here.
    </p>
  );
}
