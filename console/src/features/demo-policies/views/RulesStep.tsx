import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { PlusIcon } from "../../../shared/components/astryx/icons";
import { blankRule } from "../../../shared/services/demo/policy-library";
import { strictestWins } from "../constants/choices";
import { RuleCard } from "./RuleCard";
import type { StepProps } from "./StepBody";
import { StepNotes } from "./StepNotes";

export function RulesStep({ draft, records, onChange, isTried }: StepProps & { isTried: boolean }) {
  const { rules } = draft;
  // A number no rule has yet, so a removed rule's id is never used again beside it.
  const nextId = () => {
    let count = rules.length + 1;
    while (rules.some((rule) => rule.id === `rule-${count}`)) count += 1;
    return `rule-${count}`;
  };
  return (
    <>
      <div className="flex flex-col gap-1">
        <Heading level={2}>Build the rules</Heading>
        <Text as="p" color="secondary">
          Each rule is a sentence. Change any part of it.
        </Text>
      </div>
      <ol aria-label="Rules" className="flex flex-col gap-3">
        {rules.map((rule, index) => (
          <RuleCard
            key={rule.id}
            rule={rule}
            number={index + 1}
            who={draft}
            items={records.items}
            isTried={isTried}
            onChange={(next) =>
              onChange({ ...draft, rules: rules.map((one) => (one.id === rule.id ? next : one)) })
            }
            onRemove={
              rules.length > 1
                ? () => onChange({ ...draft, rules: rules.filter((one) => one.id !== rule.id) })
                : undefined
            }
          />
        ))}
      </ol>
      <Button
        label="Add a rule"
        className="self-start"
        icon={<Icon icon={PlusIcon} size="xsm" />}
        onClick={() => onChange({ ...draft, rules: [...rules, blankRule(nextId())] })}
      />
      {rules.length > 1 ? (
        <StepNotes
          notes={[
            { status: "info", title: "If more than one rule applies", description: strictestWins },
          ]}
        />
      ) : null}
    </>
  );
}
