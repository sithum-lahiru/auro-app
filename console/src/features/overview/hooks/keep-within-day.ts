/**
 * `placeholderData` for a summary span: the last span's answer stays on screen
 * while the next one loads, but only when both start at the same midnight. A
 * new day loads with nothing, so the old day's numbers are never shown as the
 * new day's (design.md, decision 1).
 */
export function keepWithinDay(from: string) {
  return <T>(previous: T | undefined, previousQuery?: { queryKey: readonly unknown[] }) => {
    const span = previousQuery?.queryKey[1] as { from?: string } | undefined;
    return span?.from === from ? previous : undefined;
  };
}
