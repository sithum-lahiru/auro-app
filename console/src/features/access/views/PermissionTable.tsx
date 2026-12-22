import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import {
  pixel,
  proportional,
  Table,
  type TableColumn,
  TableSelectionToolbar,
  useTableSelection,
  useTableSelectionState,
} from "@astryxdesign/core/Table";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { formatDate } from "../../../shared/utils/format";
import type { AccessItem, ItemStatus } from "../services/access-types";
import { describeGrants } from "../utils/grants";
import { ItemName } from "./ItemName";
import { OwnerName } from "./OwnerName";

export type PermissionTableProps = {
  status: ItemStatus;
  /** The items to show, already filtered. */
  items: AccessItem[];
  /** Every item, to name the servers an agent uses. */
  allItems: AccessItem[];
  canChange: boolean;
  emptyTitle: string;
  onOpen: (id: string) => void;
  onApprove: (ids: string[]) => void;
  onStop: (ids: string[]) => void;
};

export function PermissionTable(props: PermissionTableProps) {
  if (props.status === "new" && props.canChange) return <ReviewTable {...props} />;
  return (
    <Table
      aria-label="Agents and MCP servers"
      data={props.items}
      columns={columnsFor(props)}
      idKey="id"
      hasHover
      emptyState={<EmptyState title={props.emptyTitle} isCompact />}
    />
  );
}

/** Items waiting for review, with checkboxes to approve or reject several at once. */
function ReviewTable(props: PermissionTableProps) {
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(new Set());
  const { selectionConfig, selectionState } = useTableSelectionState({
    data: props.items,
    idKey: "id",
    selectedKeys,
    setSelectedKeys,
  });
  const selection = useTableSelection({ ...selectionConfig, getRowLabel: (item) => item.name });
  // Only what's on screen counts: a reviewed or filtered-out item may still be ticked.
  const ids = props.items.filter((item) => selectedKeys.has(item.id)).map((item) => item.id);

  return (
    <div className="flex flex-col gap-3">
      {/* The bar always holds its place. If it only appeared with the first tick, the
          rows would move down, and the next click would tick the wrong agent. */}
      <div className="flex min-h-13 flex-col justify-center">
        {ids.length > 0 ? (
          <TableSelectionToolbar
            selection={{ ...selectionState, selectedCount: ids.length }}
            startContent={
              <>
                <Button
                  label="Approve"
                  variant="primary"
                  size="sm"
                  onClick={() => props.onApprove(ids)}
                />
                <Button label="Reject" size="sm" onClick={() => props.onStop(ids)} />
              </>
            }
          />
        ) : (
          <Text type="supporting" color="secondary">
            Tick several to approve or reject them together.
          </Text>
        )}
      </div>
      <Table
        aria-label="Agents and MCP servers"
        data={props.items}
        columns={columnsFor(props)}
        idKey="id"
        hasHover
        plugins={{ selection }}
        emptyState={<EmptyState title={props.emptyTitle} isCompact />}
      />
    </div>
  );
}

/** Lets the review table fit a 1024px window with its buttons in view. */
const narrow = proportional(1, { minWidth: 88 });

function columnsFor(props: PermissionTableProps): TableColumn<AccessItem>[] {
  const name: TableColumn<AccessItem> = {
    key: "name",
    header: "Name",
    width: proportional(2, { minWidth: 160 }),
    renderCell: (item) => <ItemName item={item} onOpen={props.onOpen} />,
  };
  const owner: TableColumn<AccessItem> = {
    key: "owner",
    header: "Owner",
    renderCell: (item) => <OwnerName item={item} />,
  };
  const newestOf = (item: AccessItem, kind: "allowed" | "refused") =>
    item.history.find((entry) => entry.kind === kind);

  if (props.status === "new") {
    const columns: TableColumn<AccessItem>[] = [
      name,
      { key: "createdBy", header: "Created by", width: narrow },
      {
        key: "found",
        header: "First seen",
        width: narrow,
        renderCell: (item) => (item.found ? formatDate(item.found.at) : "Not known"),
      },
      {
        key: "activity",
        header: "Last 7 days",
        width: narrow,
        renderCell: (item) => item.found?.activity ?? "Not known",
      },
    ];
    if (props.canChange) {
      columns.push({
        key: "actions",
        // The hidden label is placed against this box. Placed against the page, it would
        // escape the table's scroll area and widen the page.
        header: (
          <span className="relative block">
            <span className="sr-only">Actions</span>
          </span>
        ),
        width: pixel(164),
        align: "end",
        renderCell: (item) => (
          <span className="inline-flex gap-1">
            <Button
              label={`Approve ${item.name}`}
              size="sm"
              onClick={() => props.onApprove([item.id])}
            >
              Approve
            </Button>
            <Button
              label={`Reject ${item.name}`}
              variant="ghost"
              size="sm"
              onClick={() => props.onStop([item.id])}
            >
              Reject
            </Button>
          </span>
        ),
      });
    }
    return columns;
  }

  if (props.status === "blocked") {
    return [
      name,
      owner,
      {
        key: "by",
        header: "Blocked by",
        renderCell: (item) => newestOf(item, "refused")?.who ?? "Not known",
      },
      {
        key: "on",
        header: "Blocked on",
        renderCell: (item) => {
          const entry = newestOf(item, "refused");
          return entry ? formatDate(entry.at) : "Not known";
        },
      },
      {
        key: "why",
        header: "Why",
        width: proportional(2),
        renderCell: (item) => newestOf(item, "refused")?.why ?? "Not known",
      },
    ];
  }

  return [
    name,
    owner,
    {
      key: "uses",
      header: "Can use",
      width: proportional(2),
      renderCell: (item) =>
        item.connection
          ? `${item.connection.tools.length} tools`
          : describeGrants(item.grants, props.allItems),
    },
    {
      key: "given",
      header: "Access given",
      renderCell: (item) => {
        const entry = newestOf(item, "allowed");
        if (!entry) return <Text color="secondary">Before Auro kept this</Text>;
        return (
          <span className="flex flex-col">
            <Text>{formatDate(entry.at)}</Text>
            <Text type="supporting" color="secondary">
              by {entry.who}
            </Text>
          </span>
        );
      },
    },
    {
      key: "reviewed",
      header: "Last reviewed",
      renderCell: (item) => (item.lastReviewed ? formatDate(item.lastReviewed) : "Not yet"),
    },
  ];
}
