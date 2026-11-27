import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Card, Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { useNewestPackQuery } from "../hooks/use-newest-pack-query";
import { NewestPack } from "../views/NewestPack";

/** The newest evidence pack. With none yet, the View says so. */
export function LatestEvidenceSection() {
  const query = useNewestPackQuery();
  return (
    <Card title="Evidence">
      {query.isPending ? (
        <Spinner label="Loading the newest evidence pack" />
      ) : query.isError && query.data === undefined ? (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          onRetry={() => query.refetch()}
        />
      ) : (
        <NewestPack pack={query.data} />
      )}
    </Card>
  );
}
