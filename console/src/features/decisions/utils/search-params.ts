import { oneOf } from "../../../shared/utils/search-params";
import { EntryPoint, Result } from "../services/decision-types";

/** The view state of /decisions. The cursor is never here (ADR-030). */
export type DecisionsSearch = {
  entryPoint?: EntryPoint;
  result?: Result;
  decision?: string;
};

/** The part of the view state that filters the list. */
export type DecisionsFilter = Pick<DecisionsSearch, "entryPoint" | "result">;

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Keeps the search params /decisions understands. A bad value is dropped, so it
 * falls back to the default, which is no filter and nothing open (ADR-017).
 */
export function validateDecisionsSearch(raw: Record<string, unknown>): DecisionsSearch {
  const search: DecisionsSearch = {};
  const entryPoint = oneOf(EntryPoint, raw.entryPoint);
  if (entryPoint) search.entryPoint = entryPoint;
  const result = oneOf(Result, raw.result);
  if (result) search.result = result;
  if (typeof raw.decision === "string" && uuidPattern.test(raw.decision)) {
    search.decision = raw.decision;
  }
  return search;
}
