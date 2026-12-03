import { ListWithPanel } from "../../../shared/components/layout/ListWithPanel";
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
      <ListWithPanel
        panel={
          search.decision ? (
            <DecisionDetailSection id={search.decision} onClose={onClose} />
          ) : undefined
        }
      >
        <DecisionListSection filter={filter} selectedId={search.decision} onOpen={onOpen} />
      </ListWithPanel>
    </div>
  );
}
