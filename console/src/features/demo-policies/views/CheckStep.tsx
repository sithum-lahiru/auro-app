import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { AllowedIcon, RefusedIcon } from "../../../shared/components/astryx/icons";
import { checksOf, effectOf } from "../../../shared/services/demo/policy-rules";
import type { DemoPolicy, PolicyContent } from "../../../shared/services/demo/policy-types";
import { strictestWins } from "../constants/choices";
import { EffectList } from "./EffectList";
import type { StepProps } from "./StepBody";
import { type StepNote, StepNotes } from "./StepNotes";

const card = "flex flex-col gap-3 rounded-panel border border-line p-4";

/** The other policies that are on and have a rule about the same thing. */
function overlapping(draft: PolicyContent, others: DemoPolicy[]) {
  return others.filter((policy) =>
    policy.rules.some(
      (rule) =>
        !rule.fixed &&
        draft.rules.some(
          (one) => !one.fixed && one.trigger === rule.trigger && one.target === rule.target,
        ),
    ),
  );
}

export function CheckStep({ draft, records }: StepProps) {
  const checks = checksOf(draft, records.items);
  const passes = checks.every((check) => !check.problem);
  const overlaps = overlapping(
    draft,
    records.policies.filter((policy) => policy.mode === "on" && policy.id !== draft.changing),
  );
  const notes: StepNote[] = [];
  if (!passes) {
    notes.push({
      status: "warning",
      title: "This policy can't be switched on yet.",
      description: "Go back and fix it, or save it as Off.",
    });
  }
  if (overlaps.length > 0) {
    notes.push({
      status: "info",
      title: `${overlaps.map((policy) => policy.name).join(", ")} already covers some of the same actions.`,
      description: strictestWins,
    });
  }
  return (
    <>
      <Heading level={2}>Check</Heading>
      <ul aria-label="Checks" className={card}>
        {checks.map(({ label, problem }) => (
          <li key={label} className="flex gap-2.5">
            <span className="pt-0.5">
              <Icon
                icon={problem ? RefusedIcon : AllowedIcon}
                color={problem ? "error" : "success"}
                size="sm"
              />
            </span>
            <span className="flex flex-col">
              <Text>
                <span className="sr-only">{problem ? "Failed: " : "Passed: "}</span>
                {label}
              </Text>
              {problem ? <span className="text-danger-text">{problem}</span> : null}
            </span>
          </li>
        ))}
      </ul>
      {passes ? (
        <section className={card}>
          <Heading level={3}>What changes if it is on</Heading>
          <EffectList
            effects={effectOf({ ...draft, id: draft.changing }, true, records)}
            rules={draft.rules}
          />
        </section>
      ) : null}
      <StepNotes notes={notes} />
    </>
  );
}
