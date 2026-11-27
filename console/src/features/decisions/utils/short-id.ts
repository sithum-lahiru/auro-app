/**
 * A decision's short id, for the detail panel's title: the last eight
 * characters of its id, in two fours. The first eight wouldn't tell decisions
 * apart. An id is a UUIDv7, whose first eight are the top of its timestamp,
 * so decisions made in the same minute share them.
 */
export function shortId(id: string) {
  const tail = id.slice(-8);
  return `${tail.slice(0, 4)}·${tail.slice(4)}`;
}

/** A record hash's first and last four characters. A hash too short to shorten is shown whole. */
export function shortHash(hash: string) {
  return hash.length > 8 ? `${hash.slice(0, 4)}…${hash.slice(-4)}` : hash;
}
