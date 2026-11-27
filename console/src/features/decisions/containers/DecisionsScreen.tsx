import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Button } from "../../../shared/components/ui";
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
 * The decision log: the range and filters above the list, and the open decision beside it.
 * The panel sticks to the top, so it stays in view beside a row far down.
 */
export function DecisionsScreen({ search, onFilterChange, onOpen, onClose }: DecisionsScreenProps) {
  const filter: DecisionsFilter = {
    range: search.range,
    entryPoint: search.entryPoint,
    result: search.result,
  };
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Audit trail"
        description="Every decision from the gateway, live hooks and activity checks, in one place."
        actions={
          // The export isn't built yet, so the button is there and switched off.
          <Button variant="secondary" isDisabled>
            Export to SIEM
          </Button>
        }
      />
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
