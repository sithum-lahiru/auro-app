import { Tab, TabList } from "@astryxdesign/core/TabList";

export type StatusOption<T extends string> = { value: T; label: string; count: number };

export type StatusFilterProps<T extends string> = {
  options: StatusOption<T>[];
  value: T;
  onChange: (value: T) => void;
};

/** One underlined tab per status with its count. Choosing one changes the list below. */
export function StatusFilter<T extends string>(props: StatusFilterProps<T>) {
  return (
    <TabList
      aria-label="Status"
      value={props.value}
      hasDivider
      onChange={(value) => {
        const option = props.options.find((one) => one.value === value);
        if (option) props.onChange(option.value);
      }}
    >
      {props.options.map((option) => (
        <Tab key={option.value} value={option.value} label={`${option.label} ${option.count}`} />
      ))}
    </TabList>
  );
}
