import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useDecisionsListQuery } from "../hooks/use-decisions-list-query";
import type { DecisionsFilter } from "../utils/search-params";
import { DecisionTable } from "../views/DecisionTable";

export type DecisionListSectionProps = {
  filter: DecisionsFilter;
  selectedId?: string;
  onOpen: (id: string) => void;
};

export function DecisionListSection({ filter, selectedId, onOpen }: DecisionListSectionProps) {
  const query = useDecisionsListQuery(filter);
  if (query.isPending) {
    return <Spinner label="Loading decisions" className="self-center" />;
  }
  // A failed Load more or background refresh keeps the rows already loaded.
  if (query.isError && query.data === undefined) {
    return (
      <LoadProblem
        title={problemOf(query.error)?.title}
        denied={statusOf(query.error) === 403}
        onRetry={() => query.refetch()}
      />
    );
  }
  if (query.data.length === 0) {
    return (
      <EmptyState
        title="No decisions"
        description={
          filter.entryPoint || filter.result
            ? "Nothing in the last 30 days matches these filters."
            : "Nothing in the last 30 days."
        }
      />
    );
  }
  return (
    <DecisionTable
      decisions={query.data}
      selectedId={selectedId}
      onOpen={onOpen}
      hasMore={query.hasNextPage}
      isLoadingMore={query.isFetchingNextPage}
      onLoadMore={() => query.fetchNextPage()}
      loadMoreError={
        query.isFetchNextPageError
          ? (problemOf(query.error)?.title ?? "The next page didn't load.")
          : undefined
      }
    />
  );
}
