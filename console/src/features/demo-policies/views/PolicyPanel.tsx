import { Heading } from "@astryxdesign/core/Heading";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { Tab, TabList } from "@astryxdesign/core/TabList";
import { Text } from "@astryxdesign/core/Text";
import { DescriptionList } from "../../../shared/components/ui";
import { modeLabels } from "../../../shared/services/demo/demo-service";
import { capitalize, whoText } from "../../../shared/services/demo/policy-rules";
import { type DemoPolicy, PolicyMode } from "../../../shared/services/demo/policy-types";
import { formatDay } from "../../../shared/utils/format";
import { countOf } from "../../../shared/utils/plural";
import { modeMeanings } from "../constants/choices";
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
  /** Without it, the person can't change policies. */
  onModeChange?: (mode: PolicyMode) => void;
};

const applyingMs = 5 * 60_000;

function originText({ libraryId, isFromFile }: DemoPolicy, hasSettings: boolean) {
  if (!libraryId) return isFromFile ? "Added from a policy file" : "Written by your organization";
  return hasSettings
    ? "Auro library. You can change its settings, but not its rules. To change the rules, use Copy and edit"
    : "Auro library. It has no settings to change. To change the rules, use Copy and edit";
}

/** What a policy does and what has happened to it. */
export function PolicyPanel(props: PolicyPanelProps) {
  const { policy, agentCount, hasSettings, view, onViewChange, onModeChange } = props;
  const last = policy.history[0]?.at;
  const isNew = last !== undefined && Date.now() - Date.parse(last) < applyingMs;
  return (
    <>
      <Text as="p">{policy.purpose}</Text>
      <div className="flex flex-col gap-2">
        {onModeChange ? (
          <SegmentedControl
            label="Status"
            size="sm"
            className="self-start"
            value={policy.mode}
            onChange={(value) => {
              const mode = Object.values(PolicyMode).find((one) => one === value);
              if (mode && mode !== policy.mode) onModeChange(mode);
            }}
          >
            {Object.values(PolicyMode).map((mode) => (
              <SegmentedControlItem key={mode} value={mode} label={modeLabels[mode]} />
            ))}
          </SegmentedControl>
        ) : null}
        <Text as="p" color="secondary">
          {modeMeanings[policy.mode]}
          {isNew ? " The last change takes effect within 5 minutes." : ""}
        </Text>
      </div>
      <TabList
        aria-label="Policy"
        value={view}
        hasDivider
        onChange={(value) => onViewChange(value === "log" ? PolicyView.log : PolicyView.rules)}
      >
        <Tab value={PolicyView.rules} label="Rules" />
        <Tab value={PolicyView.log} label="Audit log" />
      </TabList>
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
                value: `${policy.version}${last ? `, ${formatDay(last)}` : ""}`,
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
