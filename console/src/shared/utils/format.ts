import type { PrincipalRef, ResourceRef } from "../services/ref-types";

const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });

/** A timestamp from the API, in the viewer's locale and time zone. */
export function formatTime(iso: string) {
  return dateTime.format(new Date(iso));
}

// A plain date, such as a pack's period, names the same day in every time zone.
const date = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });

/** A date from the API, with no time, in the viewer's locale. */
export function formatDate(isoDate: string) {
  return date.format(new Date(isoDate));
}

/** A principal or resource by name, or by ID when the registry has no name for it. */
export function refName(ref: PrincipalRef | ResourceRef) {
  return ref.displayName ?? ref.id;
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

type Unit = "minute" | "hour" | "day";

const unitFormats = (unitDisplay: "short" | "long"): Record<Unit, Intl.NumberFormat> => ({
  minute: new Intl.NumberFormat(undefined, { style: "unit", unit: "minute", unitDisplay }),
  hour: new Intl.NumberFormat(undefined, { style: "unit", unit: "hour", unitDisplay }),
  day: new Intl.NumberFormat(undefined, { style: "unit", unit: "day", unitDisplay }),
});
const shortUnits = unitFormats("short");
const longUnits = unitFormats("long");
const relative = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });

/** A span of at least a minute in its largest whole unit, rounded down: 90 minutes is 1 hour. */
function wholeUnit(ms: number): [number, Unit] {
  if (ms < hour) return [Math.floor(ms / minute), "minute"];
  if (ms < day) return [Math.floor(ms / hour), "hour"];
  return [Math.floor(ms / day), "day"];
}

/**
 * How long ago something was asked, such as "9 min", for the Waiting column.
 * Under a minute, or a time ahead of this clock, is "just now". One whole day
 * reads "yesterday", as the mockup has it. It counts 24-hour spans, not
 * calendar days.
 */
export function formatWaited(iso: string, now = Date.now()) {
  const ms = now - Date.parse(iso);
  if (ms < minute) return "just now";
  const [count, unit] = wholeUnit(ms);
  if (unit === "day" && count === 1) return relative.format(-1, "day");
  return shortUnits[unit].format(count);
}

/**
 * When a pending approval expires, such as "Expires in 23 hours". One past its
 * expiry stays pending until the notifier's next tick, so it says so.
 */
export function formatExpiresIn(iso: string, now = Date.now()) {
  const ms = Date.parse(iso) - now;
  if (ms <= 0) return "Past its expiry";
  if (ms < minute) return "Expires in under a minute";
  const [count, unit] = wholeUnit(ms);
  return `Expires in ${longUnits[unit].format(count)}`;
}
