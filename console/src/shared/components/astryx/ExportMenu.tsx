import { DropdownMenu } from "@astryxdesign/core/DropdownMenu";
import { Icon } from "@astryxdesign/core/Icon";
import { DownloadIcon } from "./icons";

export type ExportMenuProps = {
  /** There's nothing to save. */
  isDisabled: boolean;
  items: { label: string; onClick: () => void }[];
};

/** Saves what's listed as a file, in the format picked. */
export function ExportMenu({ isDisabled, items }: ExportMenuProps) {
  return (
    <DropdownMenu
      button={{
        label: "Export",
        tooltip: "Export",
        icon: <Icon icon={DownloadIcon} size="xsm" />,
        isIconOnly: true,
        isDisabled,
      }}
      hasChevron={false}
      // It's at the table's right end, so its list opens towards the left.
      alignment="end"
      menuWidth={160}
      items={items}
    />
  );
}
