import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { DecisionDetailSection } from "../sections/DecisionDetailSection";
import { DecisionListSection } from "../sections/DecisionListSection";
import type { DecisionsFilter, DecisionsSearch } from "../utils/search-params";
import { DecisionFilters } from "../views/DecisionFilters";

export type DecisionsScreenProps = {
  search: DecisionsSearch;
  onFilterChange: (filter: DecisionsFilter) => void;
  onOpen: (id: string) => void;
  onClose: () => void;
};

/**
 * The decision log: filters above the list, and the open decision beside it.
 * The panel sticks to the top, so it stays in view beside a row far down.
 */
export function DecisionsScreen({ search, onFilterChange, onOpen, onClose }: DecisionsScreenProps) {
  const filter: DecisionsFilter = { entryPoint: search.entryPoint, result: search.result };
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title="Audit trail" />
      <DecisionFilters filter={filter} onChange={onFilterChange} />
      <div className="flex items-start gap-6">
        <div className="flex min-w-0 flex-1 flex-col">
          <DecisionListSection filter={filter} selectedId={search.decision} onOpen={onOpen} />
        </div>
        {search.decision ? (
          <div className="sticky top-8 w-96 shrink-0">
            <DecisionDetailSection id={search.decision} onClose={onClose} />
          </div>
        ) : null}
      </div>
    </div>
  );
}
