import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Card, Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import {
  useActivePoliciesQuery,
  useActivePolicyCountQuery,
} from "../hooks/use-active-policies-query";
import { ActivePolicies } from "../views/ActivePolicies";

/** The active policies, with how many there are beside the title when the summary has it. */
export function ActivePoliciesSection() {
  const query = useActivePoliciesQuery();
  const { data: count } = useActivePolicyCountQuery();
  return (
    <Card title="Active policies" aside={count === undefined ? undefined : `${count} active`}>
      {query.isPending ? (
        <Spinner label="Loading active policies" />
      ) : query.isError && query.data === undefined ? (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          onRetry={() => query.refetch()}
        />
      ) : query.data.length === 0 ? (
        <p className="text-ink-muted">No policy is active.</p>
      ) : (
        <ActivePolicies policies={query.data} hasMore={query.hasNextPage} />
      )}
    </Card>
  );
}
