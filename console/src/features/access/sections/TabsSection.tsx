import { Tab, TabList } from "@astryxdesign/core/TabList";
import { useAccessQuery } from "../hooks/use-access-query";
import { AccessTab } from "../utils/search-params";

/** The page's two tabs. Approvals has the side menu's badge, for the requests waiting for anyone. */
export function TabsSection(props: { tab: AccessTab; onChange: (tab: AccessTab) => void }) {
  const { data } = useAccessQuery();
  const waiting = data?.requests.filter((request) => request.status === "waiting").length;
  // The line reaches the panel's edges: out through SessionFrame's padding, and
  // back in by 12px less, a tab's own padding, so its text starts under the title's.
  return (
    <div className="-mx-8 xl:-mx-15">
      <TabList
        className="px-5 xl:px-12"
        value={props.tab}
        hasDivider
        onChange={(value) => {
          const tab = Object.values(AccessTab).find((one) => one === value);
          if (tab) props.onChange(tab);
        }}
      >
        <Tab value="permissions" label="Permissions" />
        <Tab
          value="approvals"
          label="Approvals"
          endContent={
            waiting ? (
              <>
                <span className="sr-only">, {waiting} waiting</span>
                <span
                  aria-hidden="true"
                  className="min-w-5 rounded-full bg-accent-tint px-1.5 text-center text-sm leading-5 font-medium text-accent-text"
                >
                  {waiting}
                </span>
              </>
            ) : undefined
          }
        />
      </TabList>
    </div>
  );
}
