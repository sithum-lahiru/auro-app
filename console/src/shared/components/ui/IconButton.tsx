import { Button as AriaButton } from "react-aria-components";
import { cx } from "./class-names";
import { Icon, type IconName } from "./Icon";
import { Tooltip } from "./Tooltip";

/** A quiet button that shows only an icon. Its label is its name and its tooltip. */
export type IconButtonProps = {
  label: string;
  icon: IconName;
  onPress: () => void;
  className?: string;
};

export function IconButton({ label, icon, onPress, className }: IconButtonProps) {
  return (
    <Tooltip text={label}>
      <AriaButton
        aria-label={label}
        onPress={onPress}
        className={cx(
          "flex size-8 flex-none cursor-pointer items-center justify-center rounded-md text-ink-muted outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset data-hovered:bg-raised/60 data-hovered:text-ink data-pressed:bg-raised",
          className,
        )}
      >
        <Icon name={icon} className="size-3.5" />
      </AriaButton>
    </Tooltip>
  );
}
