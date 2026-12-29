import { Label, Radio, RadioGroup } from "react-aria-components";
import { cx } from "./class-names";

export type SegmentedOption = { id: string; label: string };

/**
 * A controlled choice of one from a short list, drawn as one bar. The chosen
 * option follows `value` only, and a choice is reported through `onChange`.
 * The label names the group for a screen reader and isn't drawn.
 */
export type SegmentedControlProps = {
  label: string;
  options: SegmentedOption[];
  value: string;
  onChange: (id: string) => void;
  className?: string;
};

// The chosen segment is heavier and bordered, so it isn't marked by colour alone.
const segment =
  "cursor-pointer rounded-tag border border-transparent px-3 py-1 text-sm font-medium text-ink-muted outline-none data-hovered:text-ink data-selected:border-line data-selected:bg-surface data-selected:font-semibold data-selected:text-ink data-selected:shadow-(--shadow-sm) data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas";

export function SegmentedControl({
  label,
  options,
  value,
  onChange,
  className,
}: SegmentedControlProps) {
  return (
    <RadioGroup
      value={value}
      onChange={onChange}
      orientation="horizontal"
      className={cx("inline-flex", className)}
    >
      <Label className="sr-only">{label}</Label>
      <div className="inline-flex gap-0.5 rounded-md bg-surface-2 p-0.5">
        {options.map((option) => (
          <Radio key={option.id} value={option.id} className={segment}>
            {option.label}
          </Radio>
        ))}
      </div>
    </RadioGroup>
  );
}
