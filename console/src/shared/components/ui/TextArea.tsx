import { TextArea as AriaTextArea, Label, Text, TextField } from "react-aria-components";
import { cx } from "./class-names";

/**
 * A controlled multi-line field. The description is read with the label when
 * the field takes focus, so a limit belongs there. With `maxLength`, a count
 * shows under the field. It's plain text, not a live region, so a screen reader
 * doesn't read it out on each keystroke.
 */
export type TextAreaProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  description?: string;
  maxLength?: number;
  /** Shown and focusable, but not editable. */
  isReadOnly?: boolean;
  className?: string;
};

export function TextArea({
  label,
  value,
  onChange,
  description,
  maxLength,
  isReadOnly,
  className,
}: TextAreaProps) {
  return (
    <TextField
      value={value}
      onChange={onChange}
      maxLength={maxLength}
      isReadOnly={isReadOnly}
      className={cx("flex flex-col gap-1", className)}
    >
      <Label className="text-xs font-medium text-ink-muted">{label}</Label>
      <AriaTextArea
        rows={3}
        className="resize-y rounded-md border border-control-line bg-surface px-3 py-2 text-sm text-ink outline-none read-only:bg-canvas read-only:text-ink-muted data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas"
      />
      {description || maxLength !== undefined ? (
        <div className="flex justify-between gap-4 text-xs text-ink-muted">
          {description ? <Text slot="description">{description}</Text> : <span />}
          {maxLength !== undefined ? (
            <span>
              {value.length} of {maxLength}
            </span>
          ) : null}
        </div>
      ) : null}
    </TextField>
  );
}
