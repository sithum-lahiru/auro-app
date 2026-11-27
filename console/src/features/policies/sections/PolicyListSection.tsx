import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { usePoliciesListQuery } from "../hooks/use-policies-list-query";
import { PolicyTable } from "../views/PolicyTable";

export type PolicyListSectionProps = {
  selectedKey?: string;
  onOpen: (key: string) => void;
};

export function PolicyListSection({ selectedKey, onOpen }: PolicyListSectionProps) {
  const query = usePoliciesListQuery();
  if (query.isPending) {
    return <Spinner label="Loading policies" className="self-center" />;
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
        title="No policies yet"
        description="They appear after the first apply from Git."
      />
    );
  }
  return (
    <PolicyTable
      policies={query.data}
      selectedKey={selectedKey}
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
