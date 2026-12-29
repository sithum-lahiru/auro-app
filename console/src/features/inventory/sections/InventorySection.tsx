import { DropdownMenu } from "@astryxdesign/core/DropdownMenu";
import { Selector } from "@astryxdesign/core/Selector";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { SearchBox } from "../../../shared/components/astryx/SearchBox";
import { StatusFilter, type StatusTone } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { useInventoryQuery } from "../hooks/use-inventory-query";
import { isOnPlatform, isOnTab } from "../utils/describe";
import { ExportFormat, exportText, saveInventory } from "../utils/export-file";
import { hasStatus } from "../utils/review";
import { InventoryStatus, InventoryTab, Platform } from "../utils/search-params";
import { InventoryTable } from "../views/InventoryTable";

const statuses: Record<InventoryStatus, { label: string; tone: StatusTone }> = {
  approved: { label: "Approved", tone: "allowed" },
  overdue: { label: "Review overdue", tone: "refused" },
  soon: { label: "Review due soon", tone: "waiting" },
  new: { label: "Not reviewed", tone: "waiting" },
  blocked: { label: "Blocked", tone: "refused" },
};

const platforms = [
  { value: Platform.all, label: "All platforms" },
  { value: Platform.microsoft, label: "Microsoft" },
  { value: Platform.claude, label: "Claude" },
  { value: Platform.inHouse, label: "Built in-house" },
];

export type InventorySectionProps = {
  tab: InventoryTab;
  status: InventoryStatus;
  platform: Platform;
  q: string;
  onStatusChange: (status: InventoryStatus) => void;
  onPlatformChange: (platform: Platform) => void;
  onSearchChange: (q: string) => void;
  onOpen: (id: string) => void;
};

export function InventorySection(props: InventorySectionProps) {
  const query = useInventoryQuery();
  if (!query.data) {
    return <LoadState what="inventory" isError={query.isError} onRetry={() => query.refetch()} />;
  }

  const { items } = query.data;
  const onPage = items.filter(
    (item) => isOnTab(item, props.tab) && isOnPlatform(item, props.platform),
  );
  const needle = props.q.trim().toLowerCase();
  const matches = (item: AccessItem) => item.name.toLowerCase().includes(needle);
  const shown = onPage.filter((item) => hasStatus(item, props.status) && matches(item));
  const save = (format: ExportFormat) => saveInventory(format, exportText(format, shown, items));

  return (
    <StatusSection
      label={`${shown.length} ${statuses[props.status].label.toLowerCase()}`}
      tabs={
        <StatusFilter
          value={props.status}
          onChange={props.onStatusChange}
          options={Object.values(InventoryStatus).map((status) => ({
            value: status,
            ...statuses[status],
            count: onPage.filter((item) => hasStatus(item, status)).length,
          }))}
        />
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-3 pt-4 pb-2">
        <div className="flex flex-wrap items-center gap-3">
          <SearchBox label="Search by name" value={props.q} onChange={props.onSearchChange} />
          <Selector
            label="Platform"
            isLabelHidden
            width={170}
            options={platforms}
            value={props.platform}
            onChange={(value) => {
              const platform = Object.values(Platform).find((one) => one === value);
              if (platform) props.onPlatformChange(platform);
            }}
          />
        </div>
        {/* It saves what's listed, so there's nothing to save from an empty list. */}
        <DropdownMenu
          button={{ label: "Export", isDisabled: shown.length === 0 }}
          items={[
            { label: "CSV file", onClick: () => save(ExportFormat.csv) },
            { label: "Markdown file", onClick: () => save(ExportFormat.markdown) },
          ]}
        />
      </div>
      <InventoryTable
        // A tab has its own columns, so it starts with its own sort.
        key={`${props.tab}-${props.status === "new"}`}
        tab={props.tab}
        isNew={props.status === "new"}
        items={shown}
        allItems={items}
        empty={emptyText(props, needle)}
        onOpen={props.onOpen}
      />
    </StatusSection>
  );
}

function emptyText({ tab, status }: InventorySectionProps, needle: string) {
  if (tab === InventoryTab.workflows) {
    return {
      title: "No workflows yet",
      description: "Auro lists a workflow once it signs in to the gateway with its own identity.",
    };
  }
  if (needle) return { title: "Nothing matches that name" };
  return { title: status === "new" ? "Nothing to review" : "Nothing here" };
}
