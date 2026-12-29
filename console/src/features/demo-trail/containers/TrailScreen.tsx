import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { TrailPanelSection } from "../sections/TrailPanelSection";
import { TrailSection } from "../sections/TrailSection";
import type { TrailSearch } from "../utils/search-params";

export type TrailScreenProps = {
  search: TrailSearch;
  /** A tab or filter changed. */
  onFilter: (search: TrailSearch) => void;
  /** Opens a record, or closes it with none. */
  onOpen: (id: string | undefined) => void;
};

/** Every AI action Auro checked or recorded, and every change people made in Auro. */
export function TrailScreen({ search, onFilter, onOpen }: TrailScreenProps) {
  const { record, ...filters } = search;
  return (
    <AstryxTheme>
      <div className="flex flex-col gap-5">
        <PageHeader title="Audit Trail" />
        <TrailSection filters={filters} onFilter={onFilter} onOpen={onOpen} />
      </div>
      <TrailPanelSection recordId={record} onClose={() => onOpen(undefined)} />
    </AstryxTheme>
  );
}
