import { Heading } from "@astryxdesign/core/Heading";
import { Tab } from "@astryxdesign/core/TabList";
import { PanelTabs } from "../../../shared/components/astryx/PanelTabs";
import { DescriptionList } from "../../../shared/components/ui";
import { capitalize, whoText } from "../../../shared/services/demo/policy-rules";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { formatDay } from "../../../shared/utils/format";
import { countOf } from "../../../shared/utils/plural";
import { PolicyView } from "../utils/search-params";
import { ChangeList } from "./ChangeList";
import { RuleList } from "./RuleList";

export type PolicyPanelProps = {
  policy: DemoPolicy;
  /** How many agents it covers today. */
  agentCount: number;
  /** Whether it's from the library and asks for settings. */
  hasSettings: boolean;
  view: PolicyView;
  onViewChange: (view: PolicyView) => void;
};

function originText({ libraryId, isFromFile }: DemoPolicy, hasSettings: boolean) {
  if (!libraryId) return isFromFile ? "Added from a policy file" : "Written by your organization";
  return hasSettings
    ? "Auro library. You can change its settings, but not its rules. To change the rules, use Copy and edit"
    : "Auro library. It has no settings to change. To change the rules, use Copy and edit";
}

/** What a policy does and what has happened to it. */
export function PolicyPanel(props: PolicyPanelProps) {
  const { policy, agentCount, hasSettings, view, onViewChange } = props;
  const last = policy.history[0]?.at;
  return (
    <>
      <PanelTabs
        aria-label="Policy"
        value={view}
        onChange={(value) => onViewChange(value === "log" ? PolicyView.log : PolicyView.rules)}
      >
        <Tab value={PolicyView.rules} label="Rules" />
        <Tab value={PolicyView.log} label="Audit log" />
      </PanelTabs>
      {view === "log" ? (
        <ChangeList history={policy.history} />
      ) : (
        <>
          <DescriptionList
            items={[
              {
                label: "Applies to",
                value: `${capitalize(whoText(policy))}. ${countOf(agentCount, "agent")} now`,
              },
              { label: "Last 7 days", value: policy.activity },
              { label: "Where it came from", value: originText(policy, hasSettings) },
              {
                label: "Version",
                value: `${policy.version}${last ? `, changed ${formatDay(last)}` : ""}`,
              },
            ]}
          />
          <section className="flex flex-col gap-3">
            <Heading level={3}>Rules</Heading>
            <RuleList policy={policy} />
          </section>
        </>
      )}
    </>
  );
}
