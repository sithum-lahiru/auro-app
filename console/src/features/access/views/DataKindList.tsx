import { CheckboxList, CheckboxListItem } from "@astryxdesign/core/CheckboxList";
import { Text } from "@astryxdesign/core/Text";

export type DataKindListProps = {
  tool: string;
  kinds: string[];
  value: string[];
  onChange: (kinds: string[]) => void;
};

/** The kinds of data one tool touches, any number of them. A long list scrolls. */
export function DataKindList({ tool, kinds, value, onChange }: DataKindListProps) {
  return (
    <div className="flex flex-col gap-1">
      <Text type="supporting" color="secondary">
        Select applicable
      </Text>
      {/* Five fit. With more, the sixth is cut off part way, so it shows there's more. */}
      <div className="max-h-48 overflow-y-auto rounded-md border border-field-line bg-surface p-0.5">
        <CheckboxList
          label={`Kinds of data in ${tool}`}
          isLabelHidden
          density="compact"
          value={value}
          // In the order they're listed, whatever order they were ticked in.
          onChange={(next) => onChange(kinds.filter((kind) => next.includes(kind)))}
        >
          {kinds.map((kind) => (
            <CheckboxListItem key={kind} value={kind} label={kind} className="py-1.5" />
          ))}
        </CheckboxList>
      </div>
    </div>
  );
}
