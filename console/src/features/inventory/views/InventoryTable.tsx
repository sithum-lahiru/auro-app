import { EmptyState } from "@astryxdesign/core/EmptyState";
import { proportional } from "@astryxdesign/core/Table";
import { ItemName } from "../../../shared/components/astryx/ItemName";
import { OwnerName } from "../../../shared/components/astryx/OwnerName";
import { PersonAvatar } from "../../../shared/components/astryx/PersonAvatar";
import { type SortedColumn, SortedTable } from "../../../shared/components/astryx/SortedTable";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatDay } from "../../../shared/utils/format";
import { reviewDue } from "../../../shared/utils/review";
import { timeOf } from "../../../shared/utils/sort-rows";
import { canReach, lastUsed, modelOf } from "../utils/describe";
import { InventoryTab } from "../utils/search-params";
import { ReviewDate } from "./ReviewDate";

export type InventoryTableProps = {
  tab: InventoryTab;
  /** Nobody has reviewed these, so there's how each was found, and no owner or review. */
  isNew: boolean;
  /** The items to show, already filtered. */
  items: AccessItem[];
  /** Every item, to name the servers an agent uses. */
  allItems: AccessItem[];
  empty: { title: string; description?: string };
  onOpen: (id: string) => void;
};

type Column = SortedColumn<AccessItem>;

/** The items on a tab. A row opens its details, and a heading sorts by its column. */
export function InventoryTable(props: InventoryTableProps) {
  return (
    <SortedTable
      aria-label="Inventory"
      data={props.items}
      defaultSort={{ key: "name", direction: "ascending" }}
      columns={props.isNew ? newColumns(props) : columnsFor(props)}
      idKey="id"
      emptyState={<EmptyState {...props.empty} isCompact />}
    />
  );
}

/** Wide enough for a heading and its chevrons with no word broken. A small window scrolls the table. */
const narrow = proportional(1, { minWidth: 96 });

function nameColumn(onOpen: (id: string) => void): Column {
  return {
    key: "name",
    header: "Name",
    sortBy: (item) => item.name,
    width: proportional(2, { minWidth: 170 }),
    renderCell: (item) => <ItemName item={item} onOpen={onOpen} />,
  };
}

function newColumns({ onOpen }: InventoryTableProps): Column[] {
  return [
    nameColumn(onOpen),
    {
      key: "found",
      header: "First seen",
      sortBy: (item) => timeOf(item.found?.at),
      width: narrow,
      renderCell: (item) => (item.found ? formatDay(item.found.at) : "Not known"),
    },
    {
      key: "through",
      header: "Found through",
      sortBy: (item) => item.found?.through,
      width: narrow,
      renderCell: (item) => item.found?.through ?? "Not known",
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

function columnsFor({ tab, allItems, onOpen }: InventoryTableProps): Column[] {
  const columns: Column[] = [
    nameColumn(onOpen),
    {
      key: "canReach",
      header: tab === InventoryTab.servers ? "Offers" : "Can reach",
      sortBy: (item) => canReach(item, allItems),
      width: narrow,
      renderCell: (item) => canReach(item, allItems),
    },
  ];
  // A server has no model of its own.
  if (tab !== InventoryTab.servers) {
    columns.push({
      key: "model",
      header: "Model",
      sortBy: modelOf,
      width: narrow,
      renderCell: modelOf,
    });
  }
  columns.push(
    {
      key: "review",
      header: "Review",
      sortBy: reviewDue,
      width: narrow,
      renderCell: (item) => <ReviewDate item={item} />,
    },
    {
      key: "lastUsed",
      header: "Last used",
      sortBy: (item) => timeOf(item.usage?.lastAt),
      width: narrow,
      renderCell: (item) => lastUsed(item),
    },
    {
      key: "users",
      header: "Users",
      sortBy: (item) => item.usage?.people ?? 0,
      width: proportional(1, { minWidth: 80 }),
      renderCell: (item) => item.usage?.people ?? 0,
    },
    {
      key: "owner",
      header: "Owner",
      sortBy: (item) => item.owner,
      width: narrow,
      renderCell: (item) => <OwnerName item={item} hasAvatar />,
    },
  );
  return columns;
}
