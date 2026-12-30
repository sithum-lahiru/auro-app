import { Button } from "@astryxdesign/core/Button";
import { FileInput } from "@astryxdesign/core/FileInput";
import { Heading } from "@astryxdesign/core/Heading";
import { Selector, type SelectorOptionType } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import {
  approverGroups,
  dataSources,
  modelCountries,
} from "../../../shared/services/demo/policy-library";
import { toolText, type UnknownName } from "../../../shared/services/demo/policy-rules";
import { matchKey, matchName, namesToMatch } from "../utils/draft";
import { sampleFile } from "../utils/policy-file";
import { toolOptions } from "../utils/tool-options";
import type { StepProps } from "./StepBody";
import { StepNotes } from "./StepNotes";

const maxBytes = 200_000;

export function FileStep({ draft, onChange }: StepProps) {
  const [file, setFile] = useState<File | null>(null);
  const setText = (fileText: string) => onChange({ ...draft, fileText, file: undefined });
  return (
    <>
      <div className="flex flex-col gap-1">
        <Heading level={2}>Add a policy file</Heading>
        <Text as="p" color="secondary">
          Use a file exported from another Auro.
        </Text>
      </div>
      <FileInput
        label="Policy file"
        width={520}
        accept=".txt,text/plain"
        maxSize={maxBytes}
        value={file}
        onChange={(chosen) => {
          const next = Array.isArray(chosen) ? (chosen[0] ?? null) : chosen;
          setFile(next);
          if (next) void next.text().then(setText);
        }}
      />
      <TextArea
        label="Or paste its text"
        rows={8}
        hasSpellCheck={false}
        value={draft.fileText}
        onChange={setText}
      />
      <Button
        label="Use a sample file"
        className="self-start"
        onClick={() => {
          setFile(null);
          setText(sampleFile());
        }}
      />
    </>
  );
}

const kinds: Record<UnknownName["kind"], string> = {
  tool: "Tool",
  model: "Model",
  source: "Data source",
  group: "Group",
};

export function MatchStep({ draft, records, onChange }: StepProps) {
  const names = namesToMatch(draft, records.items);
  const options: Record<UnknownName["kind"], SelectorOptionType[]> = {
    tool: toolOptions(records.items, true),
    model: Object.keys(modelCountries),
    source: Object.keys(dataSources),
    group: Object.keys(approverGroups),
  };
  return (
    <>
      <div className="flex flex-col gap-1">
        <Heading level={2}>Match names</Heading>
        <Text as="p" color="secondary">
          {names.length > 0
            ? `"${draft.name}" uses names this Auro doesn't know. Choose what each one is here.`
            : `This Auro knows every name in "${draft.name}". Nothing to match.`}
        </Text>
      </div>
      {names.map((name) => (
        <Selector
          key={matchKey(name)}
          label={`${kinds[name.kind]}: ${name.kind === "tool" ? toolText(name.name) : name.name}`}
          width={520}
          placeholder="Not matched yet"
          options={options[name.kind]}
          value={draft.matches[matchKey(name)] || undefined}
          onChange={(value) => onChange(matchName(draft, name, value))}
        />
      ))}
      {names.length > 0 ? (
        <StepNotes
          notes={[
            {
              status: "info",
              title: "You can skip this and match them later.",
              description: "The policy stays off until every name is matched.",
            },
          ]}
        />
      ) : null}
    </>
  );
}
