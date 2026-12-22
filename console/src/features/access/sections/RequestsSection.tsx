import { requestStatusLabels } from "../constants/labels";
import { useAccessQuery } from "../hooks/use-access-query";
import { useActor } from "../hooks/use-actor";
import { RequestStatus } from "../services/access-types";
import { RequestTable } from "../views/RequestTable";
import { StatusFilter } from "../views/StatusFilter";
import { requestTones } from "../views/StatusMark";
import { StatusSection } from "../views/StatusSection";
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
  const shown = requests.filter((request) => request.status === props.status);
  return (
    <div className="flex flex-col gap-5">
      <StatusFilter
        value={props.status}
        onChange={props.onStatusChange}
        options={Object.values(RequestStatus).map((status) => ({
          value: status,
          label: requestStatusLabels[status],
          count: requests.filter((request) => request.status === status).length,
        }))}
      />
      <StatusSection
        tone={requestTones[props.status]}
        title={`${shown.length} ${requestStatusLabels[props.status].toLowerCase()}`}
      >
        <RequestTable
          status={props.status}
          requests={shown}
          viewer={actor.name}
          onOpen={props.onOpen}
        />
      </StatusSection>
    </div>
  );
}
