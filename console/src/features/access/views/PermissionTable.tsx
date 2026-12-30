import { Button } from "@astryxdesign/core/Button";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { Icon } from "@astryxdesign/core/Icon";
import {
  pixel,
  proportional,
  TableSelectionToolbar,
  useTableSelection,
  useTableSelectionState,
} from "@astryxdesign/core/Table";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { ItemName } from "../../../shared/components/astryx/ItemName";
import { AllowedIcon, CrossIcon } from "../../../shared/components/astryx/icons";
import { OwnerName } from "../../../shared/components/astryx/OwnerName";
import { PersonAvatar } from "../../../shared/components/astryx/PersonAvatar";
import {
  type SortedColumn,
  SortedTable,
  type SortedTableProps,
} from "../../../shared/components/astryx/SortedTable";
import type { AccessItem, ItemStatus } from "../../../shared/services/access/access-types";
import { formatDay } from "../../../shared/utils/format";
import { describeGrants } from "../../../shared/utils/grants";
import { timeOf } from "../../../shared/utils/sort-rows";

// Pale at rest. Under the mouse or the keyboard, the solid colour with a white icon.
const approveLook =
  "bg-positive-strong text-positive-text shadow-none hover:bg-positive hover:text-positive-ink focus-visible:bg-positive focus-visible:text-positive-ink";
const rejectLook =
  "bg-danger-strong text-danger-text shadow-none hover:bg-danger hover:text-danger-ink focus-visible:bg-danger focus-visible:text-danger-ink";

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
    <SortedTable
      aria-label="Agents and MCP servers"
      data={props.items}
      columns={columnsFor(props)}
      idKey="id"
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
    // Astryx centres the tick boxes in a 36px column; 4px along, they line up with the search box.
    <div className="flex flex-col gap-3 [&_.astryx-checkbox-input]:translate-x-1">
      <SortedTable
        aria-label="Agents and MCP servers"
        data={props.items}
        columns={columnsFor(props)}
        idKey="id"
        actions={reviewActions(props)}
        defaultSort={{ key: "found", direction: "ascending" }}
        plugins={{ selection }}
        emptyState={<EmptyState title={props.emptyTitle} isCompact />}
      />
      {/* Under the rows, so the first tick doesn't move them and make the next click
          tick the wrong agent. It sticks to the window's bottom under a long list, over
          the pinned columns. */}
      {ids.length > 0 ? (
        <div className="sticky bottom-2 z-10 bg-surface py-2">
          {/* The bar keeps its own right end for the count, so the buttons go after it. */}
          <div className="flex items-center gap-2 rounded-md bg-surface-2 pr-2">
            <TableSelectionToolbar
              variant="transparent"
              className="flex-1"
              selection={{ ...selectionState, selectedCount: ids.length }}
            />
            <Button
              label="Reject"
              variant="destructive"
              size="sm"
              icon={<Icon icon={CrossIcon} size="xsm" />}
              onClick={() => props.onStop(ids)}
            />
            <Button
              label="Approve"
              variant="primary"
              size="sm"
              icon={<Icon icon={AllowedIcon} size="xsm" />}
              onClick={() => props.onApprove(ids)}
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}

/** Approve and reject, on each item waiting for review. */
function reviewActions(props: PermissionTableProps): SortedTableProps<AccessItem>["actions"] {
  return {
    header: "Actions",
    width: pixel(96),
    renderCell: (item) => (
      <span className="inline-flex gap-2">
        <Button
          label={`Approve ${item.name}`}
          tooltip="Approve"
          icon={<Icon icon={AllowedIcon} size="xsm" />}
          isIconOnly
          size="sm"
          className={approveLook}
          onClick={() => props.onApprove([item.id])}
        />
        <Button
          label={`Reject ${item.name}`}
          tooltip="Reject"
          icon={<Icon icon={CrossIcon} size="xsm" />}
          isIconOnly
          size="sm"
          className={rejectLook}
          onClick={() => props.onStop([item.id])}
        />
      </span>
    ),
  };
}

/** Lets the review table fit a 1024px window with its buttons in view. */
const narrow = proportional(1, { minWidth: 100 });
/** Wide enough for "Blocked" and the chevrons, with the word whole. */
const short = proportional(1, { minWidth: 92 });

function columnsFor(props: PermissionTableProps): SortedColumn<AccessItem>[] {
  const name: SortedColumn<AccessItem> = {
    key: "name",
    header: "Name",
    sortBy: (item) => item.name,
    width: proportional(2, { minWidth: 160 }),
    renderCell: (item) => <ItemName item={item} onOpen={props.onOpen} />,
  };
  const owner: SortedColumn<AccessItem> = {
    key: "owner",
    header: "Owner",
    width: proportional(1, { minWidth: 88 }),
    sortBy: (item) => item.owner,
    renderCell: (item) => <OwnerName item={item} hasAvatar />,
  };
  const newestOf = (item: AccessItem, kind: "allowed" | "refused") =>
    item.history.find((entry) => entry.kind === kind);

  if (props.status === "new") {
    return [
      name,
      {
        key: "found",
        header: "First seen",
        sortBy: (item) => timeOf(item.found?.at),
        width: narrow,
        renderCell: (item) => (item.found ? formatDay(item.found.at) : "Not known"),
      },
      {
        key: "activity",
        header: "Last 7 days",
        sortBy: (item) => item.found?.activity,
        width: narrow,
        renderCell: (item) => item.found?.activity ?? "Not known",
      },
      {
        key: "createdBy",
        header: "Creator",
        sortBy: (item) => item.createdBy,
        width: narrow,
        renderCell: (item) => <PersonAvatar name={item.createdBy} />,
      },
    ];
  }

  if (props.status === "blocked") {
    return [
      name,
      {
        key: "by",
        header: "Blocked by",
        width: short,
        sortBy: (item) => newestOf(item, "refused")?.who,
        renderCell: (item) => {
          const who = newestOf(item, "refused")?.who;
          return who ? <PersonAvatar name={who} /> : "Not known";
        },
      },
      {
        key: "on",
        header: "Blocked on",
        width: short,
        sortBy: (item) => timeOf(newestOf(item, "refused")?.at),
        renderCell: (item) => {
          const entry = newestOf(item, "refused");
          return entry ? formatDay(entry.at) : "Not known";
        },
      },
      {
        key: "why",
        header: "Why",
        sortBy: (item) => newestOf(item, "refused")?.why,
        width: proportional(2),
        renderCell: (item) => newestOf(item, "refused")?.why ?? "Not known",
      },
      owner,
    ];
  }

  const usesOf = (item: AccessItem) =>
    item.connection
      ? `${item.connection.tools.length} tools`
      : describeGrants(item.grants, props.allItems);
  return [
    name,
    {
      key: "uses",
      header: "Can use",
      sortBy: usesOf,
      width: proportional(2),
      renderCell: usesOf,
    },
    {
      key: "given",
      header: "Access given",
      sortBy: (item) => timeOf(newestOf(item, "allowed")?.at),
      renderCell: (item) => {
        const entry = newestOf(item, "allowed");
        if (!entry) return <Text color="secondary">Before Auro kept this</Text>;
        return (
          <span className="flex flex-col">
            <Text>{formatDay(entry.at)}</Text>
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
      width: proportional(1.4, { minWidth: 114 }),
      sortBy: (item) => timeOf(item.lastReviewed),
      renderCell: (item) => (item.lastReviewed ? formatDay(item.lastReviewed) : "Not yet"),
    },
    owner,
  ];
}
