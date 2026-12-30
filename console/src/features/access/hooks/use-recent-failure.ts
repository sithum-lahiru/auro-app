import { useEffect, useState } from "react";

const shownMs = 3_000;

/** Whether something failed in the last 3 seconds. Each failure starts the time again. */
export function useRecentFailure() {
  const [failure, setFailure] = useState<object>();
  useEffect(() => {
    if (!failure) return;
    const timer = setTimeout(() => setFailure(undefined), shownMs);
    return () => clearTimeout(timer);
  }, [failure]);
  return {
    hasFailed: failure !== undefined,
    // A new object each time, so failing twice in a row counts as two.
    fail: () => setFailure({}),
    clear: () => setFailure(undefined),
  };
}
