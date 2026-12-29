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
  const { status, pack, view, create } = search;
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
          onTabChange={(next) => onChange(next === "all" ? {} : { status: next })}
          isCreating={create === true}
          onCreatingChange={(isCreating) =>
            onChange({ status, ...(isCreating ? { create: true } : {}) })
          }
          onOpen={(id) => onChange({ pack: id })}
        />
      )}
    </AstryxTheme>
  );
}
