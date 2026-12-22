import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { matchesName } from "../utils/matches-name";
import type { LibraryFilter } from "../utils/search-params";
import { LibraryTable } from "../views/LibraryTable";
import { PolicySearch } from "../views/PolicySearch";
import { PoliciesLoader } from "./PoliciesLoader";

export type LibrarySectionProps = {
  filter: LibraryFilter;
  q: string;
  onFilterChange: (filter: LibraryFilter) => void;
  onSearchChange: (q: string) => void;
  onOpen: (key: string) => void;
};

/** The ready-made policies from Auro, by whether the client has added them. */
export function LibrarySection(props: LibrarySectionProps) {
  return (
    <PoliciesLoader>
      {(all) => {
        const library = all.filter((policy) => policy.origin === "auro_default");
        const added = library.filter((policy) => policy.status === "active");
        const available = library.filter((policy) => policy.status !== "active");
        const shown = (props.filter === "added" ? added : available).filter((policy) =>
          matchesName(policy, props.q),
        );
        return (
          <StatusSection
            label={`${shown.length} ${props.filter === "added" ? "added" : "not added"}`}
            tabs={
              <StatusFilter
                value={props.filter}
                onChange={props.onFilterChange}
                options={[
                  {
                    value: "available",
                    label: "Not added",
                    tone: "over",
                    count: available.length,
                  },
                  { value: "added", label: "Added", tone: "allowed", count: added.length },
                ]}
              />
            }
          >
            <div className="pt-4 pb-2">
              <PolicySearch value={props.q} onChange={props.onSearchChange} />
            </div>
            <LibraryTable
              policies={shown}
              emptyTitle={props.q.trim() ? "Nothing matches that name" : "Nothing here"}
              onOpen={props.onOpen}
            />
          </StatusSection>
        );
      }}
    </PoliciesLoader>
  );
}
