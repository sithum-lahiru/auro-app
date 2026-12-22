import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { ServerIcon } from "../../../shared/components/astryx/icons";
import { PersonPicture } from "../../../shared/components/astryx/PersonPicture";
import { RowName } from "../../../shared/components/astryx/RowName";
import type { AccessRequest, RequestStatus } from "../../../shared/services/access/access-types";
import { formatTime } from "../../../shared/utils/format";

export type RequestTableProps = {
  status: RequestStatus;
  requests: AccessRequest[];
  /** The signed-in person's name, shown as "You". */
  viewer: string;
  onOpen: (id: string) => void;
};

/** Requests for a person to approve one use of a tool. The tool's name opens one. */
export function RequestTable({ status, requests, viewer, onOpen }: RequestTableProps) {
  const pictureOf = (person: string) => (
    <PersonPicture name={person} label={person === viewer ? "You" : person} />
  );
  const columns: TableColumn<AccessRequest>[] = [
    {
      key: "tool",
      header: "Request",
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
    { key: "agent", header: "Asked by" },
    {
      key: "askedAt",
      header: "Asked",
      renderCell: (request) => formatTime(request.askedAt),
    },
    status === "waiting"
      ? {
          key: "askedOf",
          header: "Sent to",
          renderCell: (request) => (
            <ul className="flex -space-x-2">
              {request.askedOf.map((person) => (
                // Positioned, so its stroke is drawn over the picture before it.
                <li key={person} className="relative rounded-full ring-2 ring-surface">
                  {pictureOf(person)}
                </li>
              ))}
            </ul>
          ),
        }
      : {
          key: "decidedBy",
          header: "Decided by",
          renderCell: (request) => (request.decidedBy ? pictureOf(request.decidedBy) : "Nobody"),
        },
  ];
  return (
    <Table
      aria-label="Approval requests"
      data={requests}
      columns={columns}
      idKey="id"
      hasHover
      emptyState={<EmptyState title="No requests here" isCompact />}
    />
  );
}
