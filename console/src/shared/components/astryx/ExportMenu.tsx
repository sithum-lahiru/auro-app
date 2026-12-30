import { DropdownMenu } from "@astryxdesign/core/DropdownMenu";
import { Icon } from "@astryxdesign/core/Icon";

export type ExportMenuProps = {
  /** There's nothing to save. */
  isDisabled: boolean;
  items: { label: string; onClick: () => void }[];
};

// The box, arrow and open state are those of Astryx's Selector, which the filters
// beside it use. It stays a menu, since it does something and holds no choice.
const box =
  "group flex h-10 w-37.5 cursor-pointer items-center justify-between gap-2 rounded-md border border-field-line bg-surface px-3 text-md text-ink outline-none transition-[border-color,box-shadow] duration-125 focus-visible:border-accent focus-visible:shadow-[inset_0_0_0_2px_var(--color-accent-soft)] aria-expanded:border-accent aria-expanded:shadow-[inset_0_0_0_2px_var(--color-accent-soft)] aria-disabled:cursor-not-allowed aria-disabled:opacity-50";

/** Saves what's listed as a file, in the format picked. Looks like the dropdowns beside it. */
export function ExportMenu({ isDisabled, items }: ExportMenuProps) {
  return (
    <DropdownMenu
      renderTrigger={(trigger) => (
        // Turned off, it can still be reached with the keyboard, as Astryx's own can, but
        // gets none of what opens the menu.
        <button
          type="button"
          className={box}
          {...(isDisabled
            ? { ref: trigger.ref, id: trigger.id, "aria-haspopup": "menu", "aria-disabled": true }
            : trigger)}
        >
          Export
          <span className="flex text-ink-muted transition-transform group-aria-expanded:rotate-180">
            <Icon icon="chevronDown" size="sm" color="inherit" />
          </span>
        </button>
      )}
      items={items}
    />
  );
}
