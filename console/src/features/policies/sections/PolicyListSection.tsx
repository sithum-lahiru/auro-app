import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Selector } from "@astryxdesign/core/Selector";
import { LibraryIcon, PlusIcon, PolicyIcon } from "../../../shared/components/astryx/icons";
import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import type { PolicySummary } from "../services/policy-types";
import { matchesName } from "../utils/matches-name";
import { SourceFilter, type StatusFilterValue } from "../utils/search-params";
import { PolicySearch } from "../views/PolicySearch";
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
  status: StatusFilterValue;
  source: SourceFilter;
  q: string;
  onStatusChange: (status: StatusFilterValue) => void;
  onSourceChange: (source: SourceFilter) => void;
  onSearchChange: (q: string) => void;
  onOpen: (key: string) => void;
};

/** The policies, on or off, with a search and a filter by where they came from. */
export function PolicyListSection(props: PolicyListSectionProps) {
  return (
    <PoliciesLoader>
      {(all) => {
        const fromSource = all.filter(
          (policy) =>
            props.source === "all" || (props.source === "own") === (policy.origin === "custom"),
        );
        const on = fromSource.filter(isOn);
        const off = fromSource.filter((policy) => !isOn(policy));
        const shown = (props.status === "on" ? on : off).filter((policy) =>
          matchesName(policy, props.q),
        );
        return (
          <StatusSection
            label={`${shown.length} ${props.status}`}
            tabs={
              <StatusFilter
                value={props.status}
                onChange={props.onStatusChange}
                options={[
                  { value: "on", label: "On", tone: "allowed", count: on.length },
                  { value: "off", label: "Off", tone: "over", count: off.length },
                ]}
              />
            }
          >
            <div className="flex flex-wrap items-center justify-between gap-3 pt-4 pb-2">
              <div className="flex flex-wrap items-center gap-3">
                <PolicySearch value={props.q} onChange={props.onSearchChange} />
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
                label="New policy"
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
