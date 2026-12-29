import { Heading } from "@astryxdesign/core/Heading";
import { RadioList, RadioListItem } from "@astryxdesign/core/RadioList";
import { Selector } from "@astryxdesign/core/Selector";
import { library } from "../../../shared/services/demo/policy-library";
import { libraryDraft, newDraft, Start } from "../utils/draft";
import type { StepProps } from "./StepBody";

const starts: { value: Start; label: string; description: string }[] = [
  {
    value: Start.library,
    label: "From the Auro library",
    description: "Pick a ready-made policy and fill in your settings.",
  },
  {
    value: Start.own,
    label: "Build your own",
    description: "Build each rule as a sentence from dropdowns.",
  },
  {
    value: Start.file,
    label: "From a policy file",
    description: "Add a policy exported from another Auro.",
  },
];

export function StartStep({ draft, records, onChange }: StepProps) {
  const left = library.filter(
    ({ id }) => !records.policies.some((policy) => policy.libraryId === id),
  );
  return (
    <>
      <Heading level={2}>How do you want to start?</Heading>
      <RadioList
        label="How to start"
        isLabelHidden
        value={draft.start ?? ""}
        onChange={(value) => {
          const start = starts.find((one) => one.value === value)?.value;
          // Another way to start doesn't keep what the last one filled in.
          if (start && start !== draft.start) onChange(newDraft({ start }));
        }}
      >
        {starts.map((start) => (
          <RadioListItem key={start.value} {...start} />
        ))}
      </RadioList>
      {draft.start === "library" ? (
        <Selector
          label="Policy"
          width={420}
          placeholder={left.length > 0 ? "Choose" : "Every library policy is added"}
          isDisabled={left.length === 0}
          options={left.map(({ id, name }) => ({ value: id, label: name }))}
          value={draft.libraryId || undefined}
          onChange={(id) => onChange(libraryDraft(draft, id))}
        />
      ) : null}
    </>
  );
}
