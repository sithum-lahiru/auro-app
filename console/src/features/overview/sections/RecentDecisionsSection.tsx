import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Card, Link, Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useRecentDecisionsQuery } from "../hooks/use-recent-decisions-query";
import { RecentDecisions } from "../views/RecentDecisions";

/** The five newest decisions. Audit trail, which has the rest, is set aside for now. */
export function RecentDecisionsSection() {
  const query = useRecentDecisionsQuery();
  return (
    <Card
      title="Recent decisions"
      aside={<Link isDisabled>Audit trail</Link>}
      padding="none"
      className="min-w-0"
    >
      {query.isPending ? (
        <Spinner label="Loading recent decisions" className="m-4.5" />
      ) : query.isError && query.data === undefined ? (
        <div className="p-4.5">
          <LoadProblem
            title={problemOf(query.error)?.title}
            denied={statusOf(query.error) === 403}
            onRetry={() => query.refetch()}
          />
        </div>
      ) : query.data.length === 0 ? (
        <p className="px-4.5 pb-4.5 text-ink-muted">No decisions yet.</p>
      ) : (
        // A long rule key stays on one line, so in a narrow card the table scrolls
        // rather than run under the open panel.
        <div className="overflow-x-auto">
          <RecentDecisions decisions={query.data} />
        </div>
      )}
    </Card>
  );
}
