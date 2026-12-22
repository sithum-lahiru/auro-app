import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { LibrarySection } from "../sections/LibrarySection";
import { PolicyDetailSection } from "../sections/PolicyDetailSection";
import { PolicyListSection } from "../sections/PolicyListSection";
import { type PoliciesSearch, PoliciesTab } from "../utils/search-params";

export type PoliciesScreenProps = {
  search: PoliciesSearch;
  /** A tab or filter changed. */
  onFilter: (search: PoliciesSearch) => void;
  /** Opens a policy, or closes it with none. */
  onOpen: (key: string | undefined) => void;
};

/** The policies that govern the client's AI, and the Auro library, laid out as Access Control is. */
export function PoliciesScreen({ search, onFilter, onOpen }: PoliciesScreenProps) {
  const { policy, ...filters } = search;
  const onSearchChange = (q: string) => onFilter({ ...filters, q: q || undefined });
  return (
    <AstryxTheme>
      <div className="flex flex-col gap-8">
        <div className="flex flex-col gap-5">
          <PageHeader title="Policies" />
          <PageTabs
            tabs={[
              { value: PoliciesTab.yours, label: "Your policies" },
              { value: PoliciesTab.library, label: "Auro library" },
            ]}
            value={search.tab ?? PoliciesTab.yours}
            onChange={(tab) => onFilter(tab === "library" ? { tab } : {})}
          />
        </div>
        {search.tab === "library" ? (
          <LibrarySection
            filter={search.library ?? "available"}
            q={search.q ?? ""}
            onFilterChange={(library) =>
              onFilter({ ...filters, library: library === "added" ? library : undefined })
            }
            onSearchChange={onSearchChange}
            onOpen={onOpen}
          />
        ) : (
          <PolicyListSection
            status={search.status ?? "on"}
            source={search.source ?? "all"}
            q={search.q ?? ""}
            onStatusChange={(status) =>
              onFilter({ ...filters, status: status === "off" ? status : undefined })
            }
            onSourceChange={(source) =>
              onFilter({ ...filters, source: source === "all" ? undefined : source })
            }
            onSearchChange={onSearchChange}
            onOpen={onOpen}
          />
        )}
      </div>
      <PolicyDetailSection policyKey={policy} onClose={() => onOpen(undefined)} />
    </AstryxTheme>
  );
}
