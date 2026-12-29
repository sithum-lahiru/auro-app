import { Heading } from "@astryxdesign/core/Heading";
import { Selector, type SelectorOptionType } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { approverGroups, library, waits } from "../../../shared/services/demo/policy-library";
import type { SettingName } from "../../../shared/services/demo/policy-types";
import { countries, settingLabels } from "../constants/choices";
import { libraryDraft } from "../utils/draft";
import { toolOptions } from "../utils/tool-options";
import { RuleList } from "./RuleList";
import type { StepProps } from "./StepBody";

export function SettingsStep({ draft, records, onChange }: StepProps) {
  const needs = library.find((one) => one.id === draft.libraryId)?.needs ?? [];
  const options: Record<SettingName, SelectorOptionType[]> = {
    country: countries,
    tool: toolOptions(records.items, false),
    group: Object.keys(approverGroups),
    wait: waits,
  };
  return (
    <>
      <div className="flex flex-col gap-1">
        <Heading level={2}>{draft.name}</Heading>
        <Text as="p" color="secondary">
          {draft.purpose}
        </Text>
      </div>
      {needs.length === 0 ? (
        <Text as="p">This policy has no settings to fill in.</Text>
      ) : (
        needs.map((need) => (
          <Selector
            key={need}
            label={settingLabels[need].label}
            width={420}
            placeholder="Choose"
            options={options[need]}
            value={draft.settings[need] || undefined}
            onChange={(value) => {
              const settings = { ...draft.settings, [need]: value };
              onChange(libraryDraft({ ...draft, settings }, draft.libraryId));
            }}
          />
        ))
      )}
      <section className="flex flex-col gap-3 rounded-panel border border-line p-4">
        <Heading level={3}>Its rules</Heading>
        <RuleList policy={draft} />
      </section>
    </>
  );
}
