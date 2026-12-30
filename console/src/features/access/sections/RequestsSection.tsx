import { LoadState } from "../../../shared/components/astryx/LoadState";
import { requestTones } from "../../../shared/components/astryx/StatusBadge";
import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { requestStatusLabels } from "../../../shared/constants/access-labels";
import { useAccessQuery } from "../../../shared/hooks/use-access-query";
import { RequestStatus } from "../../../shared/services/access/access-types";
import { useActor } from "../hooks/use-actor";
import { RequestTable } from "../views/RequestTable";

export type RequestsSectionProps = {
  status: RequestStatus;
  q: string;
  onStatusChange: (status: RequestStatus) => void;
  onSearchChange: (q: string) => void;
  onOpen: (id: string) => void;
};

export function RequestsSection(props: RequestsSectionProps) {
  const query = useAccessQuery();
  const { actor } = useActor();
  if (!query.data)
    return <LoadState what="access" isError={query.isError} onRetry={() => query.refetch()} />;

  const { requests } = query.data;
  const needle = props.q.trim().toLowerCase();
  const shown = requests.filter(
    ({ status, tool, server, agent }) =>
      status === props.status &&
      [tool, server, agent].some((text) => text.toLowerCase().includes(needle)),
  );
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
      bar={{
        search: {
          label: "Search by tool or agent",
          value: props.q,
          onChange: props.onSearchChange,
        },
      }}
    >
      <RequestTable
        status={props.status}
        requests={shown}
        viewer={actor.name}
        emptyTitle={needle ? "No request matches that search" : "No requests here"}
        onOpen={props.onOpen}
      />
    </StatusSection>
  );
}
