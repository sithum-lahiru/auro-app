import { Icon } from "@astryxdesign/core/Icon";

/** Says a card or a row opens a page. It moves the way that leads when its `group/lead` is pointed at. */
export function LeadChevron() {
  return (
    <span className="flex text-ink-subtle transition duration-200 ease-out group-hover/lead:text-accent-text group-focus-visible/lead:text-accent-text motion-safe:group-hover/lead:translate-x-1 motion-safe:group-focus-visible/lead:translate-x-1">
      <Icon icon="chevronRight" size="sm" color="inherit" />
    </span>
  );
}
