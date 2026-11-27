const time = new Intl.DateTimeFormat(undefined, { timeStyle: "short" });
const dayAndTime = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
});

/**
 * A recent decision's time, as the mockup's card shows it: the time alone for
 * one from today, in the viewer's time zone, and the day too for an older one.
 */
export function recentTime(iso: string, now = new Date()) {
  const at = new Date(iso);
  return at.toDateString() === now.toDateString() ? time.format(at) : dayAndTime.format(at);
}
