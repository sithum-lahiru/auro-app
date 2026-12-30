import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PackSection } from "../sections/PackSection";
import { PacksSection } from "../sections/PacksSection";
import type { PacksSearch, PackView } from "../utils/search-params";

export type PacksScreenProps = {
  search: PacksSearch;
  onChange: (search: PacksSearch) => void;
};

/** The evidence packs, or the open one. */
export function PacksScreen({ search, onChange }: PacksScreenProps) {
  const { status, q, pack, view, create } = search;
  return (
    <AstryxTheme>
      {pack ? (
        <PackSection
          packId={pack}
          view={view ?? "report"}
          onViewChange={(next: PackView) =>
            onChange({ pack, view: next === "files" ? next : undefined })
          }
          onBack={() => onChange({})}
        />
      ) : (
        <PacksSection
          tab={status ?? "all"}
          onTabChange={(next) => onChange({ q, status: next === "all" ? undefined : next })}
          q={q ?? ""}
          onSearchChange={(next) => onChange({ status, q: next || undefined })}
          isCreating={create === true}
          onCreatingChange={(isCreating) =>
            onChange({ status, q, ...(isCreating ? { create: true } : {}) })
          }
          // With no tab or search, so the new pack is sure to be listed.
          onCreated={() => onChange({})}
          onOpen={(id) => onChange({ pack: id })}
        />
      )}
    </AstryxTheme>
  );
}
