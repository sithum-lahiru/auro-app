import type { TrailEntry, TrailRecord } from "../../../shared/services/demo/trail-types";
import type { TrailRange } from "./search-params";

const hour = 60 * 60_000;
const spans: Record<TrailRange, number> = {
  "1h": hour,
  "24h": 24 * hour,
  "7d": 7 * 24 * hour,
  "30d": 30 * 24 * hour,
  "1y": 365 * 24 * hour,
};

export type TrailFilter = { q: string; entry?: TrailEntry; range: TrailRange };

/**
 * The records on the page, before its result tabs. A full record ID finds its
 * record whatever the other filters say, since that's what an auditor pastes in.
 */
export function filterTrail(trail: TrailRecord[], filter: TrailFilter, now = Date.now()) {
  const needle = filter.q.trim().toLowerCase();
  const exact = trail.find((record) => record.id === needle);
  if (exact) return [exact];
  const since = new Date(now - spans[filter.range]).toISOString();
  return trail.filter(
    ({ id, at, agent, person, entry }) =>
      at >= since &&
      (!filter.entry || entry === filter.entry) &&
      [id, agent, person].some((text) => text?.toLowerCase().includes(needle)),
  );
}
