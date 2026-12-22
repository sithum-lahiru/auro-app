import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { InventoryPanelSection } from "../sections/InventoryPanelSection";
import { InventorySection } from "../sections/InventorySection";
import { type InventorySearch, InventoryTab } from "../utils/search-params";

export type InventoryScreenProps = {
  search: InventorySearch;
  /** A tab or filter changed. */
  onFilter: (search: InventorySearch) => void;
  /** Opens an item, or closes it with none. */
  onOpen: (id: string | undefined) => void;
  /** Goes to an item on Access Control, where it can be changed. */
  onOpenAccess: (id: string) => void;
};

/**
 * Every agent, MCP server and workflow in use, read-only, laid out as Access
 * Control is. It shows Access Control's own records, so it's demo data too.
 */
export function InventoryScreen({ search, onFilter, onOpen, onOpenAccess }: InventoryScreenProps) {
  const { open, ...filters } = search;
  return (
    <AstryxTheme>
      <div className="flex flex-col gap-8">
        <div className="flex flex-col gap-5">
          <PageHeader title="Inventory" />
          <PageTabs
            tabs={[
              { value: InventoryTab.agents, label: "Agents" },
              { value: InventoryTab.servers, label: "MCP Servers" },
              { value: InventoryTab.workflows, label: "Workflows" },
            ]}
            value={search.tab ?? InventoryTab.agents}
            onChange={(tab) => onFilter(tab === "agents" ? {} : { tab })}
          />
        </div>
        <InventorySection
          tab={search.tab ?? "agents"}
          status={search.status ?? "approved"}
          platform={search.platform ?? "all"}
          q={search.q ?? ""}
          onStatusChange={(status) =>
            onFilter({ ...filters, status: status === "approved" ? undefined : status })
          }
          onPlatformChange={(platform) =>
            onFilter({ ...filters, platform: platform === "all" ? undefined : platform })
          }
          onSearchChange={(q) => onFilter({ ...filters, q: q || undefined })}
          onOpen={onOpen}
        />
      </div>
      <InventoryPanelSection
        openId={open}
        onClose={() => onOpen(undefined)}
        onOpenAccess={onOpenAccess}
      />
    </AstryxTheme>
  );
}
