import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useEvidencePacksListQuery } from "../hooks/use-evidence-packs-list-query";
import { EvidencePackTable } from "../views/EvidencePackTable";

export function EvidencePackListSection() {
  const query = useEvidencePacksListQuery();
  if (query.isPending) {
    return <Spinner label="Loading evidence packs" className="self-center" />;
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
    return <EmptyState title="No evidence packs" description="None have been generated yet." />;
  }
  return (
    <EvidencePackTable
      packs={query.data}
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
