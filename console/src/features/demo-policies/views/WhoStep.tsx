import { CheckboxList, CheckboxListItem } from "@astryxdesign/core/CheckboxList";
import { Heading } from "@astryxdesign/core/Heading";
import { RadioList, RadioListItem } from "@astryxdesign/core/RadioList";
import { agentsIn } from "../../../shared/services/demo/policy-rules";
import { scopes } from "../constants/choices";
import type { StepProps } from "./StepBody";
import { StepNotes } from "./StepNotes";

export function WhoStep({ draft, records, onChange }: StepProps) {
  const { scope, agents } = draft;
  const all = agentsIn(records.items);
  const coversVendors =
    scope === "all" ||
    scope === "vendor" ||
    (scope === "some" && all.some(({ name, isVendor }) => isVendor && agents.includes(name)));
  return (
    <>
      <Heading level={2}>Who does it apply to?</Heading>
      <RadioList
        label="Who it applies to"
        isLabelHidden
        value={scope}
        onChange={(value) => {
          const next = scopes.find((one) => one.value === value);
          if (next) onChange({ ...draft, scope: next.value });
        }}
      >
        {scopes.map((one) => (
          <RadioListItem key={one.value} {...one} />
        ))}
      </RadioList>
      {scope === "some" ? (
        <div className="rounded-panel border border-line p-4">
          <CheckboxList
            label="Agents"
            value={agents}
            onChange={(next) => onChange({ ...draft, agents: next })}
          >
            {all.map(({ name, isVendor }) => (
              <CheckboxListItem
                key={name}
                value={name}
                label={name}
                description={isVendor ? "Vendor agent" : "Agent"}
              />
            ))}
          </CheckboxList>
        </div>
      ) : null}
      {coversVendors ? (
        <StepNotes
          notes={[
            {
              status: "info",
              title: "What vendor agents do inside their own product is checked afterwards.",
              description: "Auro applies the policy live to what passes through the Auro gateway.",
            },
          ]}
        />
      ) : null}
    </>
  );
}
