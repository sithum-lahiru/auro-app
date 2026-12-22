import type { ReactNode } from "react";
import {
  Button as AriaButton,
  Menu as AriaMenu,
  MenuItem,
  MenuTrigger,
  Popover,
} from "react-aria-components";
import { cx } from "./class-names";
import { Icon, type IconName } from "./Icon";

export type MenuOption = {
  id: string;
  label: string;
  icon: IconName;
  /** Without one, the item shows but can't be chosen. */
  onAction?: () => void;
};

/** A button that opens a short list of actions over the page, above the button. */
export type MenuProps = {
  /** Names the list for screen readers. */
  label: string;
  options: MenuOption[];
  /** What the button shows, which is also its name. */
  children: ReactNode;
  /** Less padding at the sides, for a button that shows only a picture. */
  isCompact?: boolean;
  className?: string;
};

export function Menu({ label, options, children, isCompact, className }: MenuProps) {
  return (
    <MenuTrigger>
      <AriaButton
        className={cx(
          "flex min-h-11 cursor-pointer items-center gap-2.5 rounded-md py-1.5 text-left text-md text-ink outline-none data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset data-hovered:bg-raised/20 data-pressed:bg-raised/30",
          isCompact ? "px-1.5" : "px-2.5",
          className,
        )}
      >
        {children}
      </AriaButton>
      <Popover
        placement="top start"
        className="min-w-(--trigger-width) rounded-panel border border-line bg-surface p-1.5 shadow-(--shadow-md)"
      >
        <AriaMenu
          aria-label={label}
          items={options}
          disabledKeys={options.filter((option) => !option.onAction).map((option) => option.id)}
          className="flex flex-col gap-0.5 outline-none"
        >
          {(option) => (
            <MenuItem
              id={option.id}
              textValue={option.label}
              onAction={option.onAction}
              className="flex min-h-9 cursor-pointer items-center gap-2.5 rounded-md px-2.5 py-1.5 text-md text-ink outline-none data-disabled:cursor-default data-disabled:text-ink-muted data-focus-visible:ring-2 data-focus-visible:ring-focus data-focus-visible:ring-inset data-focused:bg-row-hover"
            >
              <Icon name={option.icon} className="size-4" />
              {option.label}
            </MenuItem>
          )}
        </AriaMenu>
      </Popover>
    </MenuTrigger>
  );
}
