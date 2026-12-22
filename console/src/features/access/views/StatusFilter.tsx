import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";

export type StatusOption<T extends string> = { value: T; label: string; count: number };

export type StatusFilterProps<T extends string> = {
  options: StatusOption<T>[];
  value: T;
  onChange: (value: T) => void;
};

/** One pill per status with its count. Choosing one changes the list below. */
export function StatusFilter<T extends string>(props: StatusFilterProps<T>) {
  return (
    <SegmentedControl
      label="Status"
      // The strip it sits in is the grey behind the pills.
      className="bg-transparent"
      value={props.value}
      onChange={(value) => {
        const option = props.options.find((one) => one.value === value);
        if (option) props.onChange(option.value);
      }}
    >
      {props.options.map((option) => (
        <SegmentedControlItem
          key={option.value}
          value={option.value}
          label={`${option.label} ${option.count}`}
        />
      ))}
    </SegmentedControl>
  );
}
