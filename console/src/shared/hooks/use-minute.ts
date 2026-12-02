import { useEffect, useState } from "react";

const minute = 60_000;

/**
 * The clock reading, in ms, taken again at each minute boundary. A Section
 * passes it to its View, so a time worked out from it moves once a minute even
 * when no data changes and nothing else renders again (AURO-192 design.md,
 * decision 6).
 */
export function useMinute() {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    const next = () => {
      timer = setTimeout(
        () => {
          setNow(Date.now());
          next();
        },
        minute - (Date.now() % minute),
      );
    };
    next();
    return () => clearTimeout(timer);
  }, []);
  return now;
}
