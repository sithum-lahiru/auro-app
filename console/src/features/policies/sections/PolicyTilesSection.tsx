import { usePolicyCountsQuery } from "../hooks/use-policy-counts-query";
import { PolicyTiles } from "../views/PolicyTiles";

/**
 * The tiles. They read `data`, not `isError`, so a failed refresh keeps the
 * last counts, as the sidebar keeps its waiting count. While loading, and
 * after a failed first load, each number reads "—" with no error, so the
 * table beside them still renders (design.md, decision 2).
 */
export function PolicyTilesSection() {
  const query = usePolicyCountsQuery();
  return <PolicyTiles counts={query.data} />;
}
