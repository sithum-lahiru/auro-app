import { Tab, TabList } from "@astryxdesign/core/TabList";
import { cx } from "../../../shared/components/ui/class-names";

export type StatusOption<T extends string> = { value: T; label: string; count: number };

export type StatusFilterProps<T extends string> = {
  options: StatusOption<T>[];
  value: T;
  onChange: (value: T) => void;
};

// Folder tabs: the open one is white with a curved top, and joins the card below.
// That says which is open, so Astryx's underline is hidden, and so is the fill
// it shows on hover (its first span): the words darken instead.
const tab =
  "rounded-t-panel rounded-b-none px-4 hover:text-ink [&_.astryx-tab-indicator]:hidden [&>span:first-child]:hidden";

/** One folder tab per status, with its count. Choosing one changes the list below. */
export function StatusFilter<T extends string>(props: StatusFilterProps<T>) {
  return (
    <TabList
      aria-label="Status"
      className="rounded-t-panel bg-surface-2"
      value={props.value}
      onChange={(value) => {
        const option = props.options.find((one) => one.value === value);
        if (option) props.onChange(option.value);
      }}
    >
      {props.options.map((option) => (
        <Tab
          key={option.value}
          value={option.value}
          label={option.label}
          className={cx(tab, option.value === props.value && "bg-surface")}
          endContent={
            <span className="min-w-5 rounded-tag bg-ground px-1.5 text-center text-sm leading-5 font-medium text-ink-muted">
              {option.count}
            </span>
          }
        />
      ))}
    </TabList>
  );
}
