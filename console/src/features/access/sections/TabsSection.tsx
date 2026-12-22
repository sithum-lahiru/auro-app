import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { useAccessQuery } from "../hooks/use-access-query";
import { AccessTab } from "../utils/search-params";

/**
 * The page's two lists, as a bar of buttons beside its title. Approvals says how
 * many requests are waiting for anyone.
 */
export function TabsSection(props: { tab: AccessTab; onChange: (tab: AccessTab) => void }) {
  const { data } = useAccessQuery();
  const waiting = data?.requests.filter((request) => request.status === "waiting").length;
  return (
    <SegmentedControl
      label="View"
      value={props.tab}
      onChange={(value) => {
        const tab = Object.values(AccessTab).find((one) => one === value);
        if (tab) props.onChange(tab);
      }}
    >
      <SegmentedControlItem value="permissions" label="Permissions" />
      <SegmentedControlItem
        value="approvals"
        label={waiting ? `Approvals (${waiting})` : "Approvals"}
      />
    </SegmentedControl>
  );
}
