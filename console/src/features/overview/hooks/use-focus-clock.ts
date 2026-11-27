import { focusManager } from "@tanstack/react-query";
import { useEffect, useEffectEvent, useState } from "react";
import { nextMinute } from "../utils/summary-spans";

/**
 * The clock reading the Overview's spans are built from. It's read on mount,
 * and again when TanStack's focus manager reports focus, the same
 * `visibilitychange` the other queries refetch on. The manager also reports a
 * hide, which changes nothing. A focus in the same minute keeps the reading,
 * so the spans don't change, and calls `onSameMinute` instead, because the
 * summaries don't refetch on focus by themselves (design.md, decision 1).
 */
export function useFocusClock(onSameMinute: () => void) {
  const [clock, setClock] = useState(() => new Date());
  const onFocus = useEffectEvent(() => {
    const now = new Date();
    if (nextMinute(now).getTime() === nextMinute(clock).getTime()) {
      onSameMinute();
    } else {
      setClock(now);
    }
  });
  useEffect(
    () =>
      focusManager.subscribe((focused) => {
        if (focused) {
          onFocus();
        }
      }),
    [],
  );
  return clock;
}
