import { TextInput } from "@astryxdesign/core/TextInput";

export type SearchBoxProps = {
  /** What it searches. It's the placeholder too. */
  label: string;
  value: string;
  onChange: (value: string) => void;
};

/** The search above a list. The browser's own clear cross is hidden, since Astryx draws one. */
export function SearchBox({ label, value, onChange }: SearchBoxProps) {
  return (
    <div className="[&_input::-webkit-search-cancel-button]:hidden">
      <TextInput
        label={label}
        isLabelHidden
        type="search"
        placeholder={label}
        startIcon="search"
        hasClear
        width={260}
        value={value}
        onChange={onChange}
      />
    </div>
  );
}
