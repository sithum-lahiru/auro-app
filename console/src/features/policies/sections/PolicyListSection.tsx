import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Selector } from "@astryxdesign/core/Selector";
import { LibraryIcon, PlusIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { matchesName } from "../utils/matches-name";
import { SourceFilter } from "../utils/search-params";
import { PolicyTable } from "../views/PolicyTable";
import { PoliciesLoader } from "./PoliciesLoader";

const sources = [
  { value: SourceFilter.all, label: "All sources" },
  {
    value: SourceFilter.library,
    label: "Auro library",
    icon: <Icon icon={LibraryIcon} size="sm" />,
  },
  { value: SourceFilter.own, label: "Your own", icon: <Icon icon={PolicyIcon} size="sm" /> },
];

export type PolicyListSectionProps = {
  source: SourceFilter;
  q: string;
  onSourceChange: (source: SourceFilter) => void;
  onSearchChange: (q: string) => void;
  onOpen: (key: string) => void;
};

/** The policies, the ones that are on first, with a search and a filter by where they came from. */
export function PolicyListSection(props: PolicyListSectionProps) {
  return (
    <PoliciesLoader>
      {(all) => {
        const fromSource = all.filter(
          (policy) =>
            props.source === "all" || (props.source === "own") === (policy.origin === "custom"),
        );
        const shown = fromSource.filter((policy) => matchesName(policy, props.q));
        return (
          <StatusSection
            label={`${shown.length} ${shown.length === 1 ? "policy" : "policies"}`}
            bar={{
              search: { label: "Search policies", value: props.q, onChange: props.onSearchChange },
              filters: (
                <Selector
                  label="Source"
                  isLabelHidden
                  width={170}
                  options={sources}
                  value={props.source}
                  onChange={(value) => {
                    const source = Object.values(SourceFilter).find((one) => one === value);
                    if (source) props.onSourceChange(source);
                  }}
                />
              ),
              // Policies are written in Git for now, so this can't be used yet.
              action: (
                <Button
                  label="Create New"
                  variant="primary"
                  isDisabled
                  icon={<Icon icon={PlusIcon} size="xsm" />}
                />
              ),
            }}
          >
            <PolicyTable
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
