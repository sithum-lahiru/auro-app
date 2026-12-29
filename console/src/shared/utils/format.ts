import type { PrincipalRef, ResourceRef } from "../services/ref-types";

// Times are written in the console's own forms, not the browser's locale, so
// every viewer reads the same text, as the prototype writes it. Only the time
// zone is the viewer's own. Nothing here uses Intl (AURO-190).

const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

const twoDigits = (n: number) => String(n).padStart(2, "0");

/** The time of day on a 24-hour clock, with a two-digit hour, such as "09:26". */
function timeOfDay(at: Date) {
  return `${twoDigits(at.getHours())}:${twoDigits(at.getMinutes())}`;
}

function sameDay(a: Date, b: Date) {
  return (
    a.getFullYear() === b.getFullYear() &&
    a.getMonth() === b.getMonth() &&
    a.getDate() === b.getDate()
  );
}

/**
 * A timestamp from the API, in the viewer's time zone, such as "24 Nov, 10:39".
 * Outside the current year it gives the year too: "24 Nov 2025, 10:39".
 */
export function formatTime(iso: string, now = new Date()) {
  const at = new Date(iso);
  const year = at.getFullYear() === now.getFullYear() ? "" : ` ${at.getFullYear()}`;
  return `${at.getDate()} ${months[at.getMonth()]}${year}, ${timeOfDay(at)}`;
}

/** A recent time: the time alone, "10:39", for one from today, and a timestamp otherwise. */
export function formatRecent(iso: string, now = new Date()) {
  const at = new Date(iso);
  return sameDay(at, now) ? timeOfDay(at) : formatTime(iso, now);
}

/**
 * A date from the API, with no time, such as "1 Nov 2026". A plain date, such as
 * a pack's period, names the same day in every time zone, so it's read in UTC.
 */
export function formatDate(isoDate: string) {
  const at = new Date(isoDate);
  return `${at.getUTCDate()} ${months[at.getUTCMonth()]} ${at.getUTCFullYear()}`;
}

/** The day a timestamp from the API falls on, in the viewer's time zone, such as "1 Nov 2026". */
export function formatDay(iso: string) {
  const at = new Date(iso);
  return `${at.getDate()} ${months[at.getMonth()]} ${at.getFullYear()}`;
}

/** A timestamp in UTC, as evidence writes it, such as "1 Nov 2026, 10:39 UTC". */
export function formatUtc(iso: string) {
  const at = new Date(iso);
  return `${formatDate(iso)}, ${twoDigits(at.getUTCHours())}:${twoDigits(at.getUTCMinutes())} UTC`;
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
