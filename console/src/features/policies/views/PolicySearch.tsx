import { TextInput } from "@astryxdesign/core/TextInput";

/** The search box above a list of policies. */
export function PolicySearch(props: { value: string; onChange: (q: string) => void }) {
  return (
    <TextInput
      label="Search policies"
      isLabelHidden
      type="search"
      placeholder="Search policies"
      startIcon="search"
      hasClear
      width={260}
      value={props.value}
      onChange={props.onChange}
    />
  );
}
