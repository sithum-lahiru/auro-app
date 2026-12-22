import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { requestStatusLabels } from "../constants/labels";
import { useAccessQuery } from "../hooks/use-access-query";
import { useActor } from "../hooks/use-actor";
import { RequestStatus } from "../services/access-types";
import { RequestTable } from "../views/RequestTable";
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
  const shown = requests.filter((request) => request.status === props.status);
  return (
    <StatusSection
      label={`${shown.length} ${requestStatusLabels[props.status].toLowerCase()}`}
      tabs={
        <StatusFilter
          value={props.status}
          onChange={props.onStatusChange}
          options={Object.values(RequestStatus).map((status) => ({
            value: status,
            label: requestStatusLabels[status],
            tone: requestTones[status],
            count: requests.filter((request) => request.status === status).length,
          }))}
        />
      }
    >
      <RequestTable
        status={props.status}
        requests={shown}
        viewer={actor.name}
        onOpen={props.onOpen}
      />
    </StatusSection>
  );
}
