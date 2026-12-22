import { requestStatusLabels } from "../constants/labels";
import { useAccessQuery } from "../hooks/use-access-query";
import { useActor } from "../hooks/use-actor";
import { RequestStatus } from "../services/access-types";
import { RequestTable } from "../views/RequestTable";
import { StatusCards } from "../views/StatusCards";
import { requestTones } from "../views/StatusMark";
import { LoadState } from "./LoadState";

export type RequestsSectionProps = {
  status: RequestStatus;
  onStatusChange: (status: RequestStatus) => void;
  onOpen: (id: string) => void;
};

export function RequestsSection(props: RequestsSectionProps) {
  const query = useAccessQuery();
  const { actor } = useActor();
  if (!query.data) return <LoadState isError={query.isError} onRetry={() => query.refetch()} />;

  const { requests } = query.data;
  return (
    <div className="flex flex-col gap-5">
      <StatusCards
        label="Status"
        value={props.status}
        onChange={props.onStatusChange}
        cards={Object.values(RequestStatus).map((status) => ({
          value: status,
          label: requestStatusLabels[status],
          tone: requestTones[status],
          count: requests.filter((request) => request.status === status).length,
        }))}
      />
      <RequestTable
        status={props.status}
        requests={requests.filter((request) => request.status === props.status)}
        viewer={actor.name}
        onOpen={props.onOpen}
      />
    </div>
  );
}
