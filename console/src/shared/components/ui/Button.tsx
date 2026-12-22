import type { Ref } from "react";
import { Button as AriaButton, type ButtonProps as AriaButtonProps } from "react-aria-components";
import { cx } from "./class-names";
import { Spinner } from "./Spinner";

export type ButtonSize = "sm" | "md";
export type ButtonVariant = "primary" | "secondary" | "danger";

/**
 * Screens pick a variant for the look, and may pass a className for layout; never a style (ADR-016).
 * React Aria supplies the behaviour and the data-* states the classes key on. With
 * `isPending`, it keeps focus and drops presses, and a spinner follows the label.
 */
export type ButtonProps = Omit<AriaButtonProps, "className" | "style"> & {
  variant?: ButtonVariant;
  /** "sm" is for tight places, such as the sidebar's footer. */
  size?: ButtonSize;
  className?: string;
  /** For a Section that moves focus to the button, such as after a panel closes. */
  ref?: Ref<HTMLButtonElement>;
};

const base =
  "inline-flex cursor-pointer items-center justify-center gap-2 rounded-md transition-colors outline-none data-pending:cursor-wait data-disabled:cursor-not-allowed data-disabled:opacity-50 data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-offset-2 data-focus-visible:ring-offset-canvas";

const variants: Record<ButtonVariant, string> = {
  primary:
    "bg-accent text-accent-ink data-hovered:bg-accent-hover data-pressed:bg-accent-press shadow-(--shadow-button) data-pressed:shadow-none",
  secondary:
    "border border-control-line bg-transparent text-ink data-hovered:bg-row-hover data-pressed:bg-line shadow-(--shadow-button-soft) data-pressed:shadow-none",
  danger:
    "bg-danger text-danger-ink data-hovered:bg-danger-hover data-pressed:bg-danger-hover shadow-(--shadow-button) data-pressed:shadow-none",
};

const sizes: Record<ButtonSize, string> = {
  sm: "min-h-8 px-3 py-1 text-sm",
  md: "min-h-10 px-4 py-2 text-md",
};

export function Button({
  variant = "primary",
  size = "md",
  className,
  children,
  ...props
}: ButtonProps) {
  return (
    <AriaButton {...props} className={cx(base, sizes[size], variants[variant], className)}>
      {(renderProps) => (
        <>
          {typeof children === "function" ? children(renderProps) : children}
          {renderProps.isPending ? <Spinner inline label="In progress" /> : null}
        </>
      )}
    </AriaButton>
  );
}
