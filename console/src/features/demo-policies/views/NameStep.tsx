import { Heading } from "@astryxdesign/core/Heading";
import { TextArea } from "@astryxdesign/core/TextArea";
import { TextInput } from "@astryxdesign/core/TextInput";
import type { StepProps } from "./StepBody";

export function NameStep({ draft, onChange }: StepProps) {
  return (
    <>
      <Heading level={2}>Name your policy</Heading>
      <TextInput
        label="Name"
        width={520}
        placeholder="For example: Case changes need a person"
        value={draft.name}
        // Cut here, since the library's one-line field has no limit of its own.
        onChange={(name) => onChange({ ...draft, name: name.slice(0, 80) })}
      />
      <TextArea
        label="What is it for?"
        description="One line, so others know why it exists."
        width={520}
        rows={3}
        htmlMaxLength={200}
        value={draft.purpose}
        onChange={(purpose) => onChange({ ...draft, purpose })}
      />
    </>
  );
}
