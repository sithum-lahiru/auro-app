import { Tab, TabList } from "@astryxdesign/core/TabList";
import { useAccessQuery } from "../hooks/use-access-query";
import { AccessTab } from "../utils/search-params";

/** The page's two tabs. Approvals says how many requests are waiting for anyone. */
export function TabsSection(props: { tab: AccessTab; onChange: (tab: AccessTab) => void }) {
  const { data } = useAccessQuery();
  const waiting = data?.requests.filter((request) => request.status === "waiting").length;
  // The line reaches the panel's edges: out through SessionFrame's padding, and
  // the same back in for the tabs.
  return (
    <div className="-mx-8 xl:-mx-15">
      <TabList
        className="px-8 xl:px-15"
        value={props.tab}
        hasDivider
        edge="outset"
        onChange={(value) => {
          const tab = Object.values(AccessTab).find((one) => one === value);
          if (tab) props.onChange(tab);
        }}
      >
        <Tab value="permissions" label="Permissions" />
        <Tab value="approvals" label={waiting ? `Approvals (${waiting})` : "Approvals"} />
      </TabList>
    </div>
  );
}
