import { Tab, TabList } from "@astryxdesign/core/TabList";
import type { ChipTone } from "../ui";
import { cx } from "../ui/class-names";
import { StatusCircle } from "../ui/StatusCircle";

/** What a status means, which picks its colour. */
export type StatusTone =
  | "waiting"
  | "allowed"
  | "refused"
  | "over"
  | "asked"
  | "changed"
  | "late"
  | "soon";

export type StatusOption<T extends string> = {
  value: T;
  label: string;
  count: number;
  tone: StatusTone;
};

export type StatusFilterProps<T extends string> = {
  options: StatusOption<T>[];
  value: T;
  onChange: (value: T) => void;
};

// Folder tabs: the open one is white with a curved top, and joins the card below.
// That says which is open, so Astryx's underline is hidden, and so is the fill
// it shows on hover (its first span): the words and count turn black instead.
const tab =
  "rounded-t-panel rounded-b-none px-4 hover:text-ink [&_.astryx-tab-indicator]:hidden [&>span:first-child]:hidden";

export const chipTones: Record<StatusTone, ChipTone> = {
  waiting: "warning",
  allowed: "success",
  refused: "danger",
  over: "neutral",
  asked: "asked",
  changed: "info",
  late: "asked",
  soon: "info",
};

/** One folder tab per status, with its circle and count. Choosing one changes the list below. */
export function StatusFilter<T extends string>(props: StatusFilterProps<T>) {
  return (
    <TabList
      aria-label="Status"
      className="overflow-clip bg-ground"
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
          icon={
            <StatusCircle
              tone={chipTones[option.tone]}
              isOutline={option.value !== props.value}
              className="size-3"
            />
          }
          className={cx(tab, option.value === props.value && "bg-surface shadow-(--shadow-tab)")}
          endContent={
            <span className="ml-0.5 text-sm font-medium">{option.count.toLocaleString("en")}</span>
          }
        />
      ))}
    </TabList>
  );
}
