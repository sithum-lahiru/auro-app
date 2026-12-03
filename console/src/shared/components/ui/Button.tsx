import type { Ref } from "react";
import { Button as AriaButton, type ButtonProps as AriaButtonProps } from "react-aria-components";
import { cx } from "./class-names";
import { Spinner } from "./Spinner";

export type ButtonVariant = "primary" | "secondary" | "danger";

/**
 * Screens pick a variant for the look, and may pass a className for layout; never a style (ADR-016).
 * React Aria supplies the behaviour and the data-* states the classes key on. With
 * `isPending`, it keeps focus and drops presses, and a spinner follows the label.
 */
export type ButtonProps = Omit<AriaButtonProps, "className" | "style"> & {
  variant?: ButtonVariant;
  className?: string;
  /** For a Section that moves focus to the button, such as after a panel closes. */
  ref?: Ref<HTMLButtonElement>;
};

const base =
  "inline-flex cursor-pointer items-center justify-center gap-2 rounded-pill px-4 py-2 text-base font-medium transition-colors outline-none data-pending:cursor-wait data-disabled:cursor-not-allowed data-disabled:opacity-50 data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas";

const variants: Record<ButtonVariant, string> = {
  primary: "bg-accent text-accent-ink data-hovered:bg-accent/90 data-pressed:bg-accent/80",
  secondary:
    "border border-line bg-transparent text-ink data-hovered:bg-row-hover data-pressed:bg-line",
  danger: "bg-danger text-danger-ink data-hovered:bg-danger/90 data-pressed:bg-danger/80",
};

export function Button({ variant = "primary", className, children, ...props }: ButtonProps) {
  return (
    <AriaButton {...props} className={cx(base, variants[variant], className)}>
      {(renderProps) => (
        <>
          {typeof children === "function" ? children(renderProps) : children}
          {renderProps.isPending ? <Spinner inline label="In progress" /> : null}
        </>
      )}
    </AriaButton>
  );
}
