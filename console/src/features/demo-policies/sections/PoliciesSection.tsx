import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { PlusIcon } from "../../../shared/components/astryx/icons";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { StatusFilter } from "../../../shared/components/astryx/StatusFilter";
import { StatusSection } from "../../../shared/components/astryx/StatusSection";
import { useDemoQuery, useIsAdmin } from "../../../shared/hooks/use-demo-query";
import { modeLabels } from "../../../shared/services/demo/demo-service";
import { PolicyMode } from "../../../shared/services/demo/policy-types";
import { countOf } from "../../../shared/utils/plural";
import { modeTones } from "../constants/choices";
import { PoliciesTable } from "../views/PoliciesTable";

export type PoliciesSectionProps = {
  /** The status to show, or every one. */
  mode?: PolicyMode;
  q: string;
  onModeChange: (mode: PolicyMode | undefined) => void;
  onSearchChange: (q: string) => void;
  onOpen: (id: string) => void;
  onNew: () => void;
};

/** The client's policies, by status, with a search. */
export function PoliciesSection(props: PoliciesSectionProps) {
  const { mode, q, onModeChange, onSearchChange, onOpen, onNew } = props;
  const { data, isError, refetch } = useDemoQuery();
  const isAdmin = useIsAdmin();
  if (!data) return <LoadState what="policies" isError={isError} onRetry={refetch} />;
  const words = q.trim().toLowerCase();
  const found = data.policies.filter(({ name, purpose }) =>
    `${name} ${purpose}`.toLowerCase().includes(words),
  );
  const shown = found.filter((policy) => !mode || policy.mode === mode);
  return (
    <StatusSection
      label={countOf(shown.length, "policy", "policies")}
      tabs={
        <StatusFilter<PolicyMode | "all">
          value={mode ?? "all"}
          onChange={(value) => onModeChange(value === "all" ? undefined : value)}
          options={[
            { value: "all", label: "All", count: found.length, tone: "over" },
            ...Object.values(PolicyMode).map((value) => ({
              value,
              label: modeLabels[value],
              count: found.filter((policy) => policy.mode === value).length,
              tone: modeTones[value],
            })),
          ]}
        />
      }
      bar={{
        search: { label: "Search policies", value: q, onChange: onSearchChange },
        action: isAdmin ? (
          <Button
            label="Create New"
            variant="primary"
            icon={<Icon icon={PlusIcon} size="xsm" />}
            onClick={onNew}
          />
        ) : undefined,
      }}
    >
      <PoliciesTable
        policies={shown}
        emptyTitle={words ? "No policy matches" : "Nothing here"}
        onOpen={onOpen}
      />
    </StatusSection>
  );
}
