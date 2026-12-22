import type { ReactNode } from "react";
import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { usePoliciesListQuery } from "../hooks/use-policies-list-query";
import type { PolicySummary } from "../services/policy-types";

/** The policies once they've all loaded, and until then why they haven't. Both tabs read the same list. */
export function PoliciesLoader({ children }: { children: (all: PolicySummary[]) => ReactNode }) {
  const query = usePoliciesListQuery();
  const { data } = query;
  // Part of a list would give wrong counts, so a page that failed is a failure.
  // A failed background refresh keeps the rows already loaded.
  if (query.isFetchNextPageError || (query.isError && data === undefined)) {
    return (
      <LoadProblem
        title={problemOf(query.error)?.title}
        denied={statusOf(query.error) === 403}
        onRetry={() => (query.isFetchNextPageError ? query.fetchNextPage() : query.refetch())}
      />
    );
  }
  if (data === undefined || query.hasNextPage) {
    return <Spinner label="Loading policies" className="self-center" />;
  }
  if (data.length === 0) {
    return (
      <EmptyState
        title="No policies yet"
        description="They appear after the first apply from Git."
      />
    );
  }
  return children(data);
}
