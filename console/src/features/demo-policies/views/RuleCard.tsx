import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { Selector, type SelectorOptionType } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import type { AccessItem } from "../../../shared/services/access/access-types";
import {
  approverGroups,
  dataSources,
  modelCountries,
  waits,
} from "../../../shared/services/demo/policy-library";
import { missingFrom, whoText } from "../../../shared/services/demo/policy-rules";
import {
  ANY,
  type BuiltRule,
  type PolicyContent,
  RuleAction,
  Trigger,
} from "../../../shared/services/demo/policy-types";
import { actionLabels, actionsFor, dataKinds, triggerLabels } from "../constants/choices";
import { changeRule } from "../utils/draft";
import { toolOptions } from "../utils/tool-options";
import { ActionChip, ruleNote } from "./RuleList";

export type RuleCardProps = {
  rule: BuiltRule;
  number: number;
  who: Pick<PolicyContent, "scope" | "agents">;
  items: AccessItem[];
  /** Whether to mark what's missing. */
  isTried: boolean;
  onChange: (rule: BuiltRule) => void;
  /** Without it, this is the only rule. */
  onRemove?: () => void;
};

// The library's dropdown has no empty value, so "any" needs a word of its own.
const anyData = "any";

const dataNotes: Record<Trigger, string> = {
  tool: "Uses the kinds of data set on each tool in Access Control.",
  model: "Uses the kind of data the agent says its prompt holds.",
  read: "Uses the kind of data the source is set to hold, or a label on the file.",
  send: "Uses the kind of data the source is set to hold, or a label on the file.",
};

/** One rule as a sentence, with a dropdown for each part that can change. */
export function RuleCard(props: RuleCardProps) {
  const { rule, number, who, items, isTried, onChange, onRemove } = props;
  const missing = missingFrom(rule);
  const note = ruleNote(rule);
  const remove = onRemove ? (
    <IconButton
      label={`Remove rule ${number}`}
      variant="ghost"
      size="sm"
      icon={<Icon icon="close" size="sm" />}
      onClick={onRemove}
    />
  ) : null;
  const frame = "flex flex-col gap-3 rounded-panel border border-line p-4";
  if (rule.fixed) {
    return (
      <li className={frame}>
        <div className="flex items-start gap-3">
          <Text className="flex-1">{rule.fixed}</Text>
          <ActionChip rule={rule} />
          {remove}
        </div>
        <Text type="supporting" color="secondary">
          Written by Auro. It can be removed, not reworded.
        </Text>
      </li>
    );
  }
  const change = (next: Partial<BuiltRule>) => onChange(changeRule(rule, next));
  const pick = (
    label: string,
    width: number,
    options: SelectorOptionType[],
    value: string,
    onPick: (value: string) => void,
    placeholder?: string,
  ) => (
    <Selector
      label={`Rule ${number}, ${label}`}
      isLabelHidden
      width={width}
      options={options}
      placeholder={placeholder}
      value={value || undefined}
      onChange={onPick}
      status={isTried && placeholder && !value ? { type: "error" } : undefined}
    />
  );
  const isSource = rule.trigger === "read" || rule.trigger === "send";
  const targets: Record<Trigger, { options: SelectorOptionType[]; placeholder: string }> = {
    tool: { options: toolOptions(items, true), placeholder: "choose a tool" },
    model: {
      options: [{ value: ANY, label: "any model" }, ...Object.keys(modelCountries)],
      placeholder: "choose a model",
    },
    read: {
      options: [{ value: ANY, label: "any data source" }, ...Object.keys(dataSources)],
      placeholder: "choose a data source",
    },
    send: {
      options: [{ value: ANY, label: "any data source" }, ...Object.keys(dataSources)],
      placeholder: "choose a data source",
    },
  };
  const { options, placeholder } = targets[rule.trigger];
  return (
    <li className={frame}>
      <div className="flex min-h-7 items-center justify-between gap-3">
        <Text weight="semibold">Rule {number}</Text>
        {remove}
      </div>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-2.5">
        <Text>When {whoText(who)}</Text>
        {pick(
          "when",
          190,
          Object.values(Trigger).map((value) => ({ value, label: triggerLabels[value] })),
          rule.trigger,
          (value) => {
            const trigger = Object.values(Trigger).find((one) => one === value);
            if (trigger) change({ trigger });
          },
        )}
        {pick("on what", 250, options, rule.target, (target) => change({ target }), placeholder)}
        <Text>{isSource ? "holding" : "that holds"}</Text>
        {pick(
          "kind of data",
          170,
          [{ value: anyData, label: "any kind of data" }, ...dataKinds],
          rule.data || anyData,
          (data) => change({ data: data === anyData ? "" : data }),
        )}
        {pick(
          "what happens",
          260,
          actionsFor[rule.trigger].map((value) => ({ value, label: actionLabels[value] })),
          rule.action,
          (value) => {
            const action = Object.values(RuleAction).find((one) => one === value);
            if (action) change({ action });
          },
          "choose what happens",
        )}
        {rule.action === "ask" ? (
          <>
            {pick(
              "who to ask",
              190,
              Object.keys(approverGroups),
              rule.to,
              (to) => change({ to }),
              "choose who to ask",
            )}
            <Text>and if nobody answers within</Text>
            {pick(
              "how long to wait",
              120,
              waits,
              rule.wait,
              (wait) => change({ wait }),
              "choose how long",
            )}
            <Text>the request expires</Text>
          </>
        ) : null}
        {rule.action === "route"
          ? pick(
              "the model to use instead",
              190,
              Object.keys(modelCountries).filter((model) => model !== rule.target),
              rule.to,
              (to) => change({ to }),
              "choose a model",
            )
          : null}
      </div>
      {isTried && missing.length > 0 ? (
        <p className="font-medium text-danger-text">
          Finish this rule: choose {missing.join(" and ")}.
        </p>
      ) : null}
      {rule.data || note ? (
        <Text type="supporting" color="secondary">
          {[rule.data ? dataNotes[rule.trigger] : "", note ?? ""].filter(Boolean).join(" ")}
        </Text>
      ) : null}
    </li>
  );
}
