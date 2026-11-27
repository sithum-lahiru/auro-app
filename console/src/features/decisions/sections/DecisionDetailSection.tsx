import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { DetailPanel, Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useDecisionQuery } from "../hooks/use-decision-query";
import { shortId } from "../utils/short-id";
import { DecisionDetailView } from "../views/DecisionDetailView";

export type DecisionDetailSectionProps = {
  id: string;
  onClose: () => void;
};

/**
 * The open decision. It loads on its own, so a failure here leaves the list
 * showing, and a failed refresh keeps the decision already loaded.
 */
export function DecisionDetailSection({ id, onClose }: DecisionDetailSectionProps) {
  const query = useDecisionQuery(id);
  return (
    <DetailPanel title={`Decision ${shortId(id)}`} itemKey={id} onClose={onClose}>
      {query.isPending ? (
        <Spinner label="Loading the decision" />
      ) : query.isError && query.data === undefined ? (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          notFound={statusOf(query.error) === 404}
          onRetry={() => query.refetch()}
        />
      ) : (
        <DecisionDetailView decision={query.data} />
      )}
    </DetailPanel>
  );
}
