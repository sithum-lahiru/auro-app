import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useAgentsListQuery } from "../hooks/use-agents-list-query";
import { useMcpServersListQuery } from "../hooks/use-mcp-servers-list-query";
import { RegistryGrid, type RegistryGroup } from "../views/RegistryGrid";

/** What a group needs from its list's infinite query. */
type ListQuery<T> = {
  isPending: boolean;
  isError: boolean;
  isFetchNextPageError: boolean;
  isFetchingNextPage: boolean;
  hasNextPage: boolean;
  data: T[] | undefined;
  error: unknown;
  refetch: () => unknown;
  fetchNextPage: () => unknown;
};

type GroupCopy = { loading: string; emptyTitle: string; emptyDescription: string };

/**
 * A list's group: its loading, error, denied or empty state as a row, or its
 * rows and Load more. Each group loads and fails on its own (design.md, decision 2).
 */
function groupOf<T>(query: ListQuery<T>, copy: GroupCopy): RegistryGroup<T> {
  if (query.isPending) {
    // Spinner is inline, so a flex row centres it in the cell. The states are
    // bare, since the grid already draws the panel.
    return {
      rows: [],
      state: (
        <div className="flex justify-center">
          <Spinner label={copy.loading} />
        </div>
      ),
    };
  }
  // A failed Load more or background refresh keeps the rows already loaded.
  if (query.isError && query.data === undefined) {
    return {
      rows: [],
      state: (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          onRetry={() => query.refetch()}
          variant="bare"
        />
      ),
    };
  }
  const rows = query.data ?? [];
  if (rows.length === 0) {
    return {
      rows,
      state: (
        <EmptyState title={copy.emptyTitle} description={copy.emptyDescription} variant="bare" />
      ),
    };
  }
  return {
    rows,
    loadMore: query.hasNextPage
      ? {
          isLoading: query.isFetchingNextPage,
          onLoadMore: () => query.fetchNextPage(),
          error: query.isFetchNextPageError
            ? (problemOf(query.error)?.title ?? "The next page didn't load.")
            : undefined,
        }
      : undefined,
  };
}

export function RegistrySection() {
  const agents = useAgentsListQuery();
  const servers = useMcpServersListQuery();
  return (
    <RegistryGrid
      agents={groupOf(agents, {
        loading: "Loading agents",
        emptyTitle: "No agents registered yet",
        emptyDescription: "They appear once an agent is declared in the registry.",
      })}
      servers={groupOf(servers, {
        loading: "Loading MCP servers",
        emptyTitle: "No MCP servers registered yet",
        emptyDescription: "They appear once a server is declared in the registry.",
      })}
    />
  );
}
