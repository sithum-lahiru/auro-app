import { PageTabs } from "../../../shared/components/astryx/PageTabs";
import { useAccessQuery } from "../../../shared/hooks/use-access-query";
import { AccessTab } from "../utils/search-params";

/**
 * The page's two tabs. Approvals has the side menu's badge, for the requests waiting for
 * anyone. It turns solid on hover, as its pale fill is lost on the tab's hover grey.
 */
export function TabsSection(props: { tab: AccessTab; onChange: (tab: AccessTab) => void }) {
  const { data } = useAccessQuery();
  const waiting = data?.requests.filter((request) => request.status === "waiting").length;
  const badge = waiting ? (
    <>
      <span className="sr-only">, {waiting} waiting</span>
      <span
        aria-hidden="true"
        className="min-w-5 rounded-full bg-warn-soft px-1.5 text-center text-sm leading-5 font-medium text-warn-text [.astryx-tab:hover_&]:bg-warn-text [.astryx-tab:hover_&]:text-neutral-50"
      >
        {waiting}
      </span>
    </>
  ) : undefined;
  return (
    <PageTabs
      value={props.tab}
      onChange={props.onChange}
      tabs={[
        { value: AccessTab.permissions, label: "Permissions" },
        { value: AccessTab.approvals, label: "Approvals", endContent: badge },
      ]}
    />
  );
}
