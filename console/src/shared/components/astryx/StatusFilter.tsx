import { Tab, TabList } from "@astryxdesign/core/TabList";
import { cx } from "../ui/class-names";

/** What a status means, which picks its colour. */
export type StatusTone = "waiting" | "allowed" | "refused" | "over";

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

const circles: Record<StatusTone, string> = {
  waiting: "text-warn-mark",
  allowed: "text-positive-text",
  refused: "text-danger-text",
  over: "text-ink-muted",
};

/** The status's colour: a filled circle on the open tab, a dotted outline on the others. */
function StatusCircle({ tone, isOpen }: { tone: StatusTone; isOpen: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={cx(
        "block size-3 rounded-full border-2 border-current",
        isOpen ? "bg-current" : "border-dotted",
        circles[tone],
      )}
    />
  );
}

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
          icon={<StatusCircle tone={option.tone} isOpen={option.value === props.value} />}
          className={cx(tab, option.value === props.value && "bg-surface shadow-(--shadow-tab)")}
          endContent={
            <span className="ml-0.5 text-sm font-medium">{option.count.toLocaleString("en")}</span>
          }
        />
      ))}
    </TabList>
  );
}
