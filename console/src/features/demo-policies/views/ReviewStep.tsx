import { Heading } from "@astryxdesign/core/Heading";
import { Link } from "@astryxdesign/core/Link";
import { RadioList, RadioListItem } from "@astryxdesign/core/RadioList";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import type { ReactNode } from "react";
import { DiffLines } from "../../../shared/components/astryx/DiffLines";
import { modeLabels } from "../../../shared/services/demo/demo-service";
import {
  capitalize,
  coveredAgents,
  diffOf,
  passesChecks,
  ruleText,
  whoText,
} from "../../../shared/services/demo/policy-rules";
import { type DemoPolicy, PolicyMode } from "../../../shared/services/demo/policy-types";
import { countOf } from "../../../shared/utils/plural";
import { modeMeanings, whenItApplies } from "../constants/choices";
import { type Step, savedMode, stepsOf } from "../utils/draft";
import type { StepProps } from "./StepBody";
import { StepNotes } from "./StepNotes";

// Record only comes first, since a new policy starts there.
const modes = [PolicyMode.record, PolicyMode.on, PolicyMode.off];
const rulesStep = { library: "settings", own: "rules", file: "match" } as const;

export type ReviewStepProps = StepProps & { before?: DemoPolicy; onEdit: (step: Step) => void };

export function ReviewStep({ draft, records, before, onChange, onEdit }: ReviewStepProps) {
  const passes = passesChecks(draft, records.items);
  const diff = before ? diffOf(before, draft) : [];
  const steps = stepsOf(draft);
  const part = (label: string, step: Step, children: ReactNode) => (
    <div className="grid grid-cols-[7rem_1fr_auto] gap-3 py-3">
      <Text color="secondary">{label}</Text>
      <div className="flex min-w-0 flex-col gap-1">{children}</div>
      {steps.includes(step) ? (
        <Link onClick={() => onEdit(step)} aria-label={`Edit ${label.toLowerCase()}`}>
          Edit
        </Link>
      ) : (
        <span />
      )}
    </div>
  );
  return (
    <>
      <Heading level={2}>{before ? "Review your changes" : "Review"}</Heading>
      <div className="divide-y divide-line rounded-panel border border-line px-4">
        {part(
          "Name",
          "name",
          <>
            <Text>{draft.name}</Text>
            <Text color="secondary">{draft.purpose}</Text>
          </>,
        )}
        {part(
          "Applies to",
          "who",
          <Text>
            {capitalize(whoText(draft))}.{" "}
            {countOf(coveredAgents(draft, records.items).length, "agent")} now
          </Text>,
        )}
        {part(
          "Rules",
          rulesStep[draft.start ?? "own"],
          draft.rules.map((rule) => (
            <Text as="p" key={rule.id}>
              {ruleText(rule, draft)}
            </Text>
          )),
        )}
      </div>
      {before ? (
        <section className="flex flex-col gap-3">
          <Heading level={3}>What you changed</Heading>
          {diff.length > 0 ? <DiffLines diff={diff} /> : <Text as="p">Nothing yet.</Text>}
        </section>
      ) : (
        <RadioList
          label="Save it as"
          value={savedMode(draft, records.items)}
          onChange={(value) => {
            const mode = modes.find((one) => one === value);
            if (mode) onChange({ ...draft, mode });
          }}
        >
          {modes.map((mode) => (
            <RadioListItem
              key={mode}
              value={mode}
              label={modeLabels[mode]}
              description={modeMeanings[mode]}
              isDisabled={mode !== "off" && !passes}
            />
          ))}
        </RadioList>
      )}
      <TextArea
        label="Why?"
        description="Kept in the audit log."
        width={620}
        rows={2}
        htmlMaxLength={500}
        value={draft.why}
        onChange={(why) => onChange({ ...draft, why })}
      />
      <StepNotes notes={[whenItApplies]} />
    </>
  );
}
