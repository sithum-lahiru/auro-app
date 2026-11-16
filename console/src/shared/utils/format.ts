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
