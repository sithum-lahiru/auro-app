import { EmptyState } from "@astryxdesign/core/EmptyState";
import {
  proportional,
  Table,
  type TableColumn,
  useTableSortable,
  useTableSortableState,
} from "@astryxdesign/core/Table";
import { ItemName } from "../../../shared/components/astryx/ItemName";
import { OwnerName } from "../../../shared/components/astryx/OwnerName";
import { PersonName } from "../../../shared/components/astryx/PersonName";
import { rowClick } from "../../../shared/components/astryx/row-click";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatDay } from "../../../shared/utils/format";
import { canReach, lastUsed, modelOf } from "../utils/describe";
import { reviewDue } from "../utils/review";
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

type Column = TableColumn<AccessItem>;

const byTime = (at: (item: AccessItem) => string | Date | undefined) => {
  const time = (item: AccessItem) => new Date(at(item) ?? 0).getTime();
  return (a: AccessItem, b: AccessItem) => time(a) - time(b);
};
const byCount = (count: (item: AccessItem) => number) => (a: AccessItem, b: AccessItem) =>
  count(a) - count(b);
const byText = (text: (item: AccessItem) => string) => (a: AccessItem, b: AccessItem) =>
  text(a).localeCompare(text(b), "en");

const comparators = {
  name: byText((item) => item.name),
  owner: byText((item) => item.owner ?? ""),
  createdBy: byText((item) => item.createdBy),
  model: byText(modelOf),
  review: byTime(reviewDue),
  lastUsed: byTime((item) => item.usage?.lastAt),
  users: byCount((item) => item.usage?.people ?? 0),
  found: byTime((item) => item.found?.at),
  through: byText((item) => item.found?.through ?? ""),
};

/** The items on a tab. A row opens its details, and a heading sorts by its column. */
export function InventoryTable(props: InventoryTableProps) {
  const { sortedData, sortConfig } = useTableSortableState<AccessItem>({
    data: props.items,
    defaultSort: [{ sortKey: "name", direction: "ascending" }],
    comparators,
    allowUnsortedState: false,
  });
  const sort = useTableSortable<AccessItem>(sortConfig);
  return (
    <Table
      aria-label="Inventory"
      data={sortedData}
      columns={props.isNew ? newColumns(props) : columnsFor(props)}
      idKey="id"
      hasHover
      plugins={{ sort, rowClick }}
      emptyState={<EmptyState {...props.empty} isCompact />}
    />
  );
}

/** Wide enough for a heading and its arrows with no word broken. A small window scrolls the table. */
const narrow = proportional(1, { minWidth: 92 });
/** Room for a picture beside the longest part of a name. */
const person = proportional(1.3, { minWidth: 120 });

function nameColumn(onOpen: (id: string) => void): Column {
  return {
    key: "name",
    header: "Name",
    sortable: true,
    width: proportional(2, { minWidth: 170 }),
    renderCell: (item) => <ItemName item={item} onOpen={onOpen} />,
  };
}

const createdBy: Column = {
  key: "createdBy",
  header: "Created by",
  sortable: true,
  width: person,
  renderCell: (item) => <PersonName name={item.createdBy} />,
};

function newColumns({ onOpen }: InventoryTableProps): Column[] {
  return [
    nameColumn(onOpen),
    createdBy,
    {
      key: "found",
      header: "First seen",
      sortable: true,
      width: narrow,
      renderCell: (item) => (item.found ? formatDay(item.found.at) : "Not known"),
    },
    {
      key: "through",
      header: "Found through",
      sortable: true,
      width: narrow,
      renderCell: (item) => item.found?.through ?? "Not known",
    },
    {
      key: "activity",
      header: "Last 7 days",
      width: narrow,
      renderCell: (item) => item.found?.activity ?? "Not known",
    },
  ];
}

function columnsFor({ tab, allItems, onOpen }: InventoryTableProps): Column[] {
  const columns: Column[] = [
    nameColumn(onOpen),
    {
      key: "owner",
      header: "Owner",
      sortable: true,
      width: person,
      renderCell: (item) => <OwnerName item={item} />,
    },
    createdBy,
    {
      key: "canReach",
      header: tab === InventoryTab.servers ? "Offers" : "Can reach",
      width: narrow,
      renderCell: (item) => canReach(item, allItems),
    },
  ];
  // A server has no model of its own.
  if (tab !== InventoryTab.servers) {
    columns.push({
      key: "model",
      header: "Model",
      sortable: true,
      width: narrow,
      renderCell: modelOf,
    });
  }
  columns.push(
    {
      key: "review",
      header: "Review",
      sortable: true,
      width: narrow,
      renderCell: (item) => <ReviewDate item={item} />,
    },
    {
      key: "lastUsed",
      header: "Last used",
      sortable: true,
      width: narrow,
      renderCell: (item) => lastUsed(item),
    },
    {
      key: "users",
      header: "Users",
      sortable: true,
      width: proportional(1, { minWidth: 80 }),
      renderCell: (item) => item.usage?.people ?? 0,
    },
  );
  return columns;
}
