import { RequestStatus } from "../../../shared/services/access/access-types";
import { TrailEntry, TrailResult } from "../../../shared/services/demo/trail-types";
import { oneOf } from "../../../shared/utils/search-params";

export const TrailRange = {
  hour: "1h",
  day: "24h",
  week: "7d",
  month: "30d",
  year: "1y",
} as const;
export type TrailRange = (typeof TrailRange)[keyof typeof TrailRange];

/** The page's tabs: every result there is, after All. */
export const TrailTab = { all: "all", ...TrailResult } as const;
export type TrailTab = (typeof TrailTab)[keyof typeof TrailTab];

/**
 * The view state of /decisions in the demo. A default stays out of the URL: every
 * result, every entry point and the last 30 days. The table's tabs are `result` under
 * All, and `answer` under Sent for approval. `record` is the open one.
 */
export type TrailSearch = {
  tab?: Exclude<TrailTab, "all">;
  result?: TrailResult;
  answer?: RequestStatus;
  entry?: TrailEntry;
  range?: Exclude<TrailRange, "30d">;
  q?: string;
  record?: string;
};

/** Keeps the values the page has, and drops anything else (ADR-017). */
export function validateTrailSearch(raw: Record<string, unknown>): TrailSearch {
  const search: TrailSearch = {};
  const tab = oneOf(TrailTab, raw.tab);
  if (tab && tab !== "all") search.tab = tab;
  const result = oneOf(TrailResult, raw.result);
  if (result && !search.tab) search.result = result;
  const answer = oneOf(RequestStatus, raw.answer);
  if (answer && search.tab === "pending") search.answer = answer;
  const entry = oneOf(TrailEntry, raw.entry);
  if (entry) search.entry = entry;
  const range = oneOf(TrailRange, raw.range);
  if (range && range !== "30d") search.range = range;
  // The router reads ?q=365 as a number, and an ID of digits alone too.
  const text = (value: unknown) => (typeof value === "number" ? String(value) : value);
  const q = text(raw.q);
  if (typeof q === "string" && q.length > 0 && q.length <= 100) search.q = q;
  const record = text(raw.record);
  if (typeof record === "string" && /^[0-9a-f]{8}$/.test(record)) search.record = record;
  return search;
}
