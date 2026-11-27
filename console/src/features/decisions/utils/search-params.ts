import { oneOf, uuidOf } from "../../../shared/utils/search-params";
import { EntryPoint, Result } from "../services/decision-types";

/**
 * The time ranges shorter than the default. 30 days is the default, so it's
 * never a value in the URL. A range is a fixed word, never a date, so a shared
 * link means "the last 24 hours" whenever it's opened.
 */
export const TimeRange = { hour: "1h", day: "24h", week: "7d" } as const;
export type TimeRange = (typeof TimeRange)[keyof typeof TimeRange];

/** The view state of /decisions. The cursor is never here (ADR-030). */
export type DecisionsSearch = {
  range?: TimeRange;
  entryPoint?: EntryPoint;
  result?: Result;
  decision?: string;
};

/** The part of the view state that filters the list. */
export type DecisionsFilter = Pick<DecisionsSearch, "range" | "entryPoint" | "result">;

/**
 * Keeps the search params /decisions understands. A bad value is dropped, so it
 * falls back to the default, which is 30 days, no filter and nothing open
 * (ADR-017). The default range is dropped too, so it stays out of the URL.
 */
export function validateDecisionsSearch(raw: Record<string, unknown>): DecisionsSearch {
  const search: DecisionsSearch = {};
  const range = oneOf(TimeRange, raw.range);
  if (range) search.range = range;
  const entryPoint = oneOf(EntryPoint, raw.entryPoint);
  if (entryPoint) search.entryPoint = entryPoint;
  const result = oneOf(Result, raw.result);
  if (result) search.result = result;
  const decision = uuidOf(raw.decision);
  if (decision) search.decision = decision;
  return search;
}
