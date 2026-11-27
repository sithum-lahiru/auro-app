import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Card, Link, Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useRecentDecisionsQuery } from "../hooks/use-recent-decisions-query";
import { RecentDecisions } from "../views/RecentDecisions";

/** The five newest decisions, with the way to the rest. */
export function RecentDecisionsSection() {
  const query = useRecentDecisionsQuery();
  return (
    <Card
      title="Recent decisions"
      aside={<Link href="/decisions">Audit trail</Link>}
      padding="none"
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
        <RecentDecisions decisions={query.data} />
      )}
    </Card>
  );
}
