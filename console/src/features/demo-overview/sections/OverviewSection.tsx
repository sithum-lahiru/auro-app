import { LoadState } from "../../../shared/components/astryx/LoadState";
import { useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { useMinute } from "../../../shared/hooks/use-minute";
import { canChangeAccess } from "../../../shared/services/access/access-rules";
import { isAction } from "../../../shared/services/demo/trail";
import { summaryOf } from "../utils/summary";
import { ActivePoliciesCard } from "../views/ActivePoliciesCard";
import { PolicyChangesCard } from "../views/PolicyChangesCard";
import { RecentDecisionsCard } from "../views/RecentDecisionsCard";
import { SummaryTiles } from "../views/SummaryTiles";
import { WaitingCard } from "../views/WaitingCard";

/** Every card reads the same records, so they load as one and their numbers agree. */
export function OverviewSection({ onOpenRecord }: { onOpenRecord: (id: string) => void }) {
  const { data, isError, refetch } = useTrailQuery();
  const { data: me } = useMeQuery();
  const now = useMinute();
  if (!data) return <LoadState what="overview" isError={isError} onRetry={refetch} />;

  const roles = me?.roles ?? [];
  const summary = summaryOf(data, { name: me?.displayName ?? "", roles }, now);
  return (
    <div className="@container flex flex-col gap-5">
      {/* An auditor reads and decides nothing, so nothing waits for them. */}
      {canChangeAccess(roles) ? (
        <WaitingCard toDecide={summary.toDecide} toReview={summary.toReview} />
      ) : null}
      <SummaryTiles summary={summary} />
      <RecentDecisionsCard
        records={data.trail.filter(isAction)}
        policies={data.policies}
        onOpen={onOpenRecord}
      />
      {/* Side by side in every window, and as tall as each other. */}
      <div className="grid grid-cols-2 gap-5">
        <ActivePoliciesCard policies={data.policies.filter((policy) => policy.mode === "on")} />
        <PolicyChangesCard policies={data.policies} />
      </div>
    </div>
  );
}
