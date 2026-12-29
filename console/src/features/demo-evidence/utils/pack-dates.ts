import { formatDate } from "../../../shared/utils/format";

// A pack's days are plain UTC dates, such as "2026-11-01", so they compare as text.

const plain = (at: Date) => at.toISOString().slice(0, 10);

export function addDays(day: string, days: number) {
  const at = new Date(day);
  at.setUTCDate(at.getUTCDate() + days);
  return plain(at);
}

/** The last day of 3 months that start on `from`. */
export function longestTo(from: string) {
  const at = new Date(from);
  const date = at.getUTCDate();
  at.setUTCMonth(at.getUTCMonth() + 3, 1);
  // A month with no such day ends on its last one: 3 months from 30 Nov is to 27 Feb.
  const daysInMonth = new Date(Date.UTC(at.getUTCFullYear(), at.getUTCMonth() + 1, 0)).getUTCDate();
  at.setUTCDate(Math.min(date, daysInMonth));
  return addDays(plain(at), -1);
}

/** The days a pack may cover: from the first record to yesterday, so it never holds half a day. */
export function daysToChoose(oldestRecord: string, now = new Date()) {
  return { first: addDays(oldestRecord.slice(0, 10), 1), last: addDays(plain(now), -1) };
}

/** The last whole month, to start the form with. */
export function lastMonth(now = new Date()) {
  const to = addDays(`${plain(now).slice(0, 7)}-01`, -1);
  return { from: `${to.slice(0, 7)}-01`, to };
}

/** What's wrong with the chosen days, or nothing. */
export function daysProblem(
  { from, to }: { from?: string; to?: string },
  { first, last }: { first: string; last: string },
) {
  if (!from || !to) return "Choose both days.";
  if (from < first) return `Auro has no records before ${formatDate(first)}.`;
  if (to > last) return "The last day can be yesterday at the latest.";
  if (to < from) return "The last day must come after the first.";
  if (to > longestTo(from)) return "Choose 3 months or less.";
  return undefined;
}
