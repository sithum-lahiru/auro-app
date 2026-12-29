import { Text } from "@astryxdesign/core/Text";
import { Chip } from "../../../shared/components/ui";
import { actionWords, ruleText } from "../../../shared/services/demo/policy-rules";
import type { BuiltRule, PolicyContent } from "../../../shared/services/demo/policy-types";
import { actionTones } from "../constants/choices";

/** What a rule can't do, said where the rule is, so nobody counts on it. */
export function ruleNote({ fixed, action, trigger }: BuiltRule) {
  if (action === "flag" && !fixed) {
    return trigger === "read"
      ? "Auro sees this only for vendor agents, and only after it happens. It flags it and stops nothing."
      : "Auro can't see this yet, so the rule won't flag anything today.";
  }
  if (action === "route") {
    return "Auro changes the model first, then checks every other rule against the new one. Where it can't change the model, such as inside a vendor's product, it blocks the prompt.";
  }
  if (action === "hide") {
    return "Auro can miss some. This covers prompts sent to a model, not tool calls or files.";
  }
  if (action === "ask") {
    return "If the assistant can't wait for an answer, Auro blocks the action and says why.";
  }
  return undefined;
}

export function ActionChip({ rule }: { rule: BuiltRule }) {
  return rule.action ? (
    <Chip tone={actionTones[rule.action]}>{actionWords[rule.action].badge}</Chip>
  ) : null;
}

export type RuleListProps = { policy: Pick<PolicyContent, "scope" | "agents" | "rules"> };

/** A policy's rules as sentences, each with what it does. */
export function RuleList({ policy }: RuleListProps) {
  return (
    <ol aria-label="Rules" className="flex flex-col divide-y divide-line">
      {policy.rules.map((rule, index) => {
        const note = ruleNote(rule);
        return (
          <li key={rule.id} className="flex items-start gap-3 py-3 first:pt-0 last:pb-0">
            <Text color="secondary">{index + 1}</Text>
            <span className="flex min-w-0 flex-1 flex-col gap-1">
              <Text>{ruleText(rule, policy)}</Text>
              {note ? (
                <Text type="supporting" color="secondary">
                  {note}
                </Text>
              ) : null}
            </span>
            <span className="shrink-0">
              <ActionChip rule={rule} />
            </span>
          </li>
        );
      })}
    </ol>
  );
}
