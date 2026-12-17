import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Card, Spinner, Text } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useObservedAgentsListQuery } from "../hooks/use-agents-list-query";
import { FoundAgentTable } from "../views/FoundAgentTable";

/**
 * The agents Auro has seen that nobody declared, in their own card below the
 * grid. It loads and fails on its own, like the grid's groups (design.md, decision 2).
 */
export function FoundAgentsSection() {
  const query = useObservedAgentsListQuery();
  return (
    <Card title="Found, not registered" padding="none">
      <FoundAgentsBody query={query} />
    </Card>
  );
}

function FoundAgentsBody({ query }: { query: ReturnType<typeof useObservedAgentsListQuery> }) {
  if (query.isPending) {
    // Spinner is inline, so a flex row centres it in the card.
    return (
      <div className="flex justify-center py-6">
        <Spinner label="Loading found agents" />
      </div>
    );
  }
  // A failed Load more or background refresh keeps the rows already loaded.
  // Bare, since the card already draws the panel.
  if (query.isError && query.data === undefined) {
    return (
      <LoadProblem
        title={problemOf(query.error)?.title}
        denied={statusOf(query.error) === 403}
        onRetry={() => query.refetch()}
        variant="bare"
      />
    );
  }
  if (query.data.length === 0) {
    return (
      <Text as="p" variant="muted" className="px-4.5 pb-4.5">
        Every agent Auro has seen is registered.
      </Text>
    );
  }
  return (
    <FoundAgentTable
      agents={query.data}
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
