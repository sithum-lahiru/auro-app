import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { defaultRange, rangeSpans } from "../constants/labels";
import { useDecisionsListQuery } from "../hooks/use-decisions-list-query";
import { useRangeStart } from "../hooks/use-range-start";
import type { DecisionsFilter } from "../utils/search-params";
import { DecisionTable } from "../views/DecisionTable";

export type DecisionListSectionProps = {
  filter: DecisionsFilter;
  selectedId?: string;
  onOpen: (id: string) => void;
};

export function DecisionListSection({ filter, selectedId, onOpen }: DecisionListSectionProps) {
  const from = useRangeStart(filter);
  const query = useDecisionsListQuery(filter, from);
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
  // While a new range or filter loads, the last answer stands in. An empty
  // one would say nothing matches before the new answer is in, so it waits.
  if (query.data.length === 0 && query.isPlaceholderData) {
    return <Spinner label="Loading decisions" className="self-center" />;
  }
  if (query.data.length === 0) {
    const span = rangeSpans[filter.range ?? defaultRange];
    return (
      <EmptyState
        title="No decisions"
        description={
          filter.entryPoint || filter.result
            ? `Nothing in the last ${span} matches these filters.`
            : `Nothing in the last ${span}.`
        }
      />
    );
  }
  // Rows kept from the last answer are dimmed and marked busy, so they don't
  // read as the new range's or filter's rows.
  return (
    <div
      aria-busy={query.isPlaceholderData}
      className={query.isPlaceholderData ? "flex flex-col opacity-60" : "flex flex-col"}
    >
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
    </div>
  );
}
