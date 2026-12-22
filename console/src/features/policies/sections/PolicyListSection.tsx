import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Selector } from "@astryxdesign/core/Selector";
import { LibraryIcon, PlusIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { SearchBox } from "../../../shared/components/astryx/SearchBox";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import type { PolicySummary } from "../services/policy-types";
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

const isOn = (policy: PolicySummary) => policy.status === "active";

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
        const shown = fromSource
          .filter((policy) => matchesName(policy, props.q))
          .sort((a, b) => Number(isOn(b)) - Number(isOn(a)));
        return (
          <StatusSection label={`${shown.length} ${shown.length === 1 ? "policy" : "policies"}`}>
            <div className="flex flex-wrap items-center justify-between gap-3 pb-2">
              <div className="flex flex-wrap items-center gap-3">
                <SearchBox
                  label="Search policies"
                  value={props.q}
                  onChange={props.onSearchChange}
                />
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
              </div>
              {/* Policies are written in Git for now, so this can't be used yet. */}
              <Button
                label="New Policy"
                variant="primary"
                isDisabled
                icon={<Icon icon={PlusIcon} size="xsm" />}
              />
            </div>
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
