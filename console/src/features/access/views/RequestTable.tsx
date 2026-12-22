import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { ServerIcon } from "../../../shared/components/astryx/icons";
import { PersonName } from "../../../shared/components/astryx/PersonName";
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
  const nameOf = (person: string) => (
    <PersonName name={person}>{person === viewer ? "You" : person}</PersonName>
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
            <ul className="flex flex-col gap-1">
              {request.askedOf.map((person) => (
                <li key={person}>{nameOf(person)}</li>
              ))}
            </ul>
          ),
        }
      : {
          key: "decidedBy",
          header: "Decided by",
          renderCell: (request) => (request.decidedBy ? nameOf(request.decidedBy) : "Nobody"),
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
