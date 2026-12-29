import { LoadState } from "../../../shared/components/astryx/LoadState";
import { useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { useMinute } from "../../../shared/hooks/use-minute";
import { canChangeAccess } from "../../../shared/services/access/access-rules";
import { packGaps, packRecords } from "../../../shared/services/demo/pack-summary";
import { isAction } from "../../../shared/services/demo/trail";
import { summaryOf } from "../utils/summary";
import { ActivePoliciesCard } from "../views/ActivePoliciesCard";
import { EvidenceCard } from "../views/EvidenceCard";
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
  const pack = data.packs[0];
  return (
    <div className="@container flex flex-col gap-5">
      <SummaryTiles summary={summary} />
      <div className="grid items-start gap-5 @4xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-5">
          {/* An auditor reads and decides nothing, so nothing waits for them. */}
          {canChangeAccess(roles) ? (
            <WaitingCard toDecide={summary.toDecide} toReview={summary.toReview} />
          ) : null}
          <RecentDecisionsCard
            records={data.trail.filter(isAction).slice(0, 8)}
            policies={data.policies}
            onOpen={onOpenRecord}
          />
        </div>
        <div className="flex min-w-0 flex-col gap-5">
          <ActivePoliciesCard policies={data.policies.filter((policy) => policy.mode === "on")} />
          <PolicyChangesCard policies={data.policies} />
          <EvidenceCard
            pack={pack}
            gapCount={
              pack?.status === "ready" ? packGaps(pack, packRecords(pack, data.trail)).length : 0
            }
            canCreate={roles.includes("admin")}
          />
        </div>
      </div>
    </div>
  );
}
