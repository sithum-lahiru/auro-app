import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Link } from "@astryxdesign/core/Link";
import { proportional, Table, type TableColumn } from "@astryxdesign/core/Table";
import { Text } from "@astryxdesign/core/Text";
import { formatTime } from "../../../shared/utils/format";
import type { AccessRequest, RequestStatus } from "../services/access-types";

export type RequestTableProps = {
  status: RequestStatus;
  requests: AccessRequest[];
  /** The signed-in person's name, shown as "You". */
  viewer: string;
  onOpen: (id: string) => void;
};

/** Requests for a person to approve one use of a tool. The tool's name opens one. */
export function RequestTable({ status, requests, viewer, onOpen }: RequestTableProps) {
  const nameOf = (person: string) => (person === viewer ? "You" : person);
  const columns: TableColumn<AccessRequest>[] = [
    {
      key: "tool",
      header: "Request",
      width: proportional(2, { minWidth: 200 }),
      renderCell: (request) => (
        <span className="flex flex-col">
          <Link color="primary" weight="medium" onClick={() => onOpen(request.id)}>
            {request.tool}
          </Link>
          <Text type="supporting" color="secondary">
            {request.server}
          </Text>
        </span>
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
          renderCell: (request) => request.askedOf.map(nameOf).join(", "),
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
