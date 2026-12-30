import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional } from "@astryxdesign/core/Table";
import { ServerIcon } from "../../../shared/components/astryx/icons";
import { PersonAvatar } from "../../../shared/components/astryx/PersonAvatar";
import { RowName } from "../../../shared/components/astryx/RowName";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import type { AccessRequest, RequestStatus } from "../../../shared/services/access/access-types";
import { formatTime } from "../../../shared/utils/format";
import { timeOf } from "../../../shared/utils/sort-rows";

export type RequestTableProps = {
  status: RequestStatus;
  requests: AccessRequest[];
  /** The signed-in person's name, shown as "You". */
  viewer: string;
  emptyTitle: string;
  onOpen: (id: string) => void;
};

/** Requests for a person to approve one use of a tool. The tool's name opens one. */
export function RequestTable(props: RequestTableProps) {
  const { status, requests, viewer, emptyTitle, onOpen } = props;
  const avatarOf = (person: string) => (
    <PersonAvatar name={person} label={person === viewer ? "You" : person} />
  );
  const columns: SortedColumn<AccessRequest>[] = [
    {
      key: "tool",
      header: "Request",
      sortBy: ({ tool }) => tool,
      width: proportional(2, { minWidth: 200 }),
      renderCell: (request) => (
        // The tool's server, with the icon it has under Permissions.
        <RowName
          icon={ServerIcon}
          name={request.tool}
          detail={request.server}
          onOpen={() => onOpen(request.id)}
        />
      ),
    },
    { key: "agent", header: "Asked by", sortBy: ({ agent }) => agent },
    {
      key: "askedAt",
      header: "Asked",
      sortBy: ({ askedAt }) => timeOf(askedAt),
      renderCell: (request) => formatTime(request.askedAt),
    },
    status === "waiting"
      ? {
          key: "askedOf",
          header: "Sent to",
          sortBy: ({ askedOf }) => askedOf.join(", "),
          renderCell: (request) => (
            <ul className="flex -space-x-1">
              {request.askedOf.map((person) => (
                // Positioned, so its stroke is drawn over the initials before it.
                <li key={person} className="relative rounded-md ring-2 ring-surface">
                  {avatarOf(person)}
                </li>
              ))}
            </ul>
          ),
        }
      : {
          key: "decidedBy",
          header: "Decided by",
          sortBy: ({ decidedBy }) => decidedBy,
          renderCell: (request) => (request.decidedBy ? avatarOf(request.decidedBy) : "Nobody"),
        },
  ];
  return (
    <SortedTable
      aria-label="Approval requests"
      data={requests}
      defaultSort={{ key: "askedAt", direction: "descending" }}
      columns={columns}
      idKey="id"
      emptyState={<EmptyState title={emptyTitle} isCompact />}
    />
  );
}
