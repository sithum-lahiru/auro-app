import type { PrincipalRef, ResourceRef } from "../services/ref-types";

// The one place that writes a date or a time, so they read the same everywhere:
// "26 Dec, 2026", and "26 Dec, 2026 - 6:32PM". They never follow the browser's
// locale, only the viewer's time zone. Nothing here uses Intl (AURO-190).

const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function dateText(year: number, month: number, date: number) {
  return `${date} ${months[month]}, ${year}`;
}

/** The time of day on a 12-hour clock, such as "6:32PM". Midnight is "12:00AM". */
function clockText(hours: number, minutes: number) {
  return `${hours % 12 || 12}:${String(minutes).padStart(2, "0")}${hours < 12 ? "AM" : "PM"}`;
}

/** A timestamp from the API, in the viewer's time zone, such as "26 Dec, 2026 - 6:32PM". */
export function formatTime(iso: string) {
  const at = new Date(iso);
  return `${formatDay(iso)} - ${clockText(at.getHours(), at.getMinutes())}`;
}

/**
 * A date from the API, with no time, such as "26 Dec, 2026". A plain date, such as
 * a pack's period, names the same day in every time zone, so it's read in UTC.
 */
export function formatDate(isoDate: string) {
  const at = new Date(isoDate);
  return dateText(at.getUTCFullYear(), at.getUTCMonth(), at.getUTCDate());
}

/** The day a timestamp from the API falls on, in the viewer's time zone, such as "26 Dec, 2026". */
export function formatDay(iso: string) {
  const at = new Date(iso);
  return dateText(at.getFullYear(), at.getMonth(), at.getDate());
}

/** A whole month, such as "Dec 2026", read in UTC as a plain date is. */
export function formatMonth(isoDate: string) {
  const at = new Date(isoDate);
  return `${months[at.getUTCMonth()]} ${at.getUTCFullYear()}`;
}

/** A timestamp in UTC, as evidence writes it, such as "26 Dec, 2026 - 6:32PM UTC". */
export function formatUtc(iso: string) {
  const at = new Date(iso);
  return `${formatDate(iso)} - ${clockText(at.getUTCHours(), at.getUTCMinutes())} UTC`;
}

/** A principal or resource by name, or by ID when the registry has no name for it. */
export function refName(ref: PrincipalRef | ResourceRef) {
  return ref.displayName ?? ref.id;
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

type Unit = "minute" | "hour" | "day";

/** A unit's name for one, and for more than one. */
type Names = readonly [one: string, many: string];

// A span's short names, as the prototype's "9 min", and the expiry line's long ones.
const shortNames: Record<Unit, Names> = {
  minute: ["min", "min"],
  hour: ["hr", "hr"],
  day: ["day", "days"],
};
const longNames: Record<Unit, Names> = {
  minute: ["minute", "minutes"],
  hour: ["hour", "hours"],
  day: ["day", "days"],
};

/** A span of at least a minute in its largest whole unit, rounded down: 90 minutes is 1 hour. */
function wholeUnit(ms: number): [number, Unit] {
  if (ms < hour) return [Math.floor(ms / minute), "minute"];
  if (ms < day) return [Math.floor(ms / hour), "hour"];
  return [Math.floor(ms / day), "day"];
}

function counted(count: number, [one, many]: Names) {
  return `${count} ${count === 1 ? one : many}`;
}

/**
 * How long something lasted, such as "9 min", from one time to another, or to
 * now with no end. Under a minute, or an end before the start from clock skew,
 * is "<1 min". It counts 24-hour spans, not calendar days, so a day is "1 day",
 * never "yesterday".
 */
export function formatSpan(fromIso: string, toIso?: string, now = Date.now()) {
  const end = toIso === undefined ? now : Date.parse(toIso);
  const ms = end - Date.parse(fromIso);
  if (ms < minute) return "<1 min";
  const [count, unit] = wholeUnit(ms);
  return counted(count, shortNames[unit]);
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
  return `Expires in ${counted(count, longNames[unit])}`;
}
