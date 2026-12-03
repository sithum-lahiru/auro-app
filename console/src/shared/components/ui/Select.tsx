import {
  Button as AriaButton,
  Select as AriaSelect,
  Label,
  ListBox,
  ListBoxItem,
  Popover,
  SelectValue,
} from "react-aria-components";
import { cx } from "./class-names";

export type SelectOption = { id: string; label: string };

/**
 * A controlled choice, for URL filters: the shown value follows `value` only,
 * and a choice is reported through `onChange`. "all" means no filter.
 */
export type SelectProps = {
  label: string;
  options: SelectOption[];
  value: string;
  onChange: (id: string) => void;
  isDisabled?: boolean;
  className?: string;
};

export function Select({ label, options, value, onChange, isDisabled, className }: SelectProps) {
  return (
    <AriaSelect
      value={value}
      isDisabled={isDisabled}
      onChange={(key) => {
        if (key !== null) onChange(String(key));
      }}
      className={cx("flex flex-col gap-1", className)}
    >
      <Label className="text-xs font-medium text-ink-muted">{label}</Label>
      <AriaButton className="inline-flex cursor-pointer items-center justify-between gap-2 rounded-md border border-control-line bg-surface px-3 py-2 text-sm text-ink outline-none data-disabled:cursor-not-allowed data-disabled:opacity-50 data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas">
        <SelectValue />
        <span aria-hidden="true">▾</span>
      </AriaButton>
      <Popover className="min-w-(--trigger-width) rounded-md border border-line bg-surface py-1 shadow-(--shadow-md)">
        <ListBox items={options} className="outline-none">
          {(option) => (
            <ListBoxItem
              id={option.id}
              textValue={option.label}
              className="flex cursor-pointer items-center justify-between gap-4 px-3 py-1.5 text-sm text-ink outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset data-focused:bg-row-hover data-selected:font-medium"
            >
              {({ isSelected }) => (
                <>
                  {option.label}
                  {isSelected ? <span aria-hidden="true">✓</span> : null}
                </>
              )}
            </ListBoxItem>
          )}
        </ListBox>
      </Popover>
    </AriaSelect>
  );
}
