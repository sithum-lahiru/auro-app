import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { DetailPanel, Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { usePolicyQuery } from "../hooks/use-policy-query";
import { PolicyDetail, PolicyHeading } from "../views/PolicyDetail";

export type PolicyDetailSectionProps = {
  policyKey: string;
  onClose: () => void;
};

/**
 * The open policy. It fetches the detail itself, since the rules are only there
 * and a shared link may name a policy past the first page (decision 4). A
 * failure here leaves the table showing.
 */
export function PolicyDetailSection({ policyKey, onClose }: PolicyDetailSectionProps) {
  const query = usePolicyQuery(policyKey);
  return (
    <DetailPanel
      // The key until the detail loads, so a screen reader hears which policy
      // when focus lands on the heading, and the not-found state names it.
      title={query.data ? <PolicyHeading policy={query.data} /> : policyKey}
      itemKey={policyKey}
      onClose={onClose}
    >
      {query.isPending ? (
        <Spinner label="Loading the policy" />
      ) : query.isError && query.data === undefined ? (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          notFound={statusOf(query.error) === 404}
          onRetry={() => query.refetch()}
        />
      ) : (
        <PolicyDetail policy={query.data} />
      )}
    </DetailPanel>
  );
}
