import { useState } from "react";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { useMinute } from "../../../shared/hooks/use-minute";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { formatSpan } from "../../../shared/utils/format";
import { usePendingApprovalsQuery } from "../hooks/use-pending-approvals-query";
import { useRefreshClock } from "../hooks/use-refresh-clock";
import { useTodaySummaryQuery } from "../hooks/use-today-summary-query";
import { useYesterdaySummaryQuery } from "../hooks/use-yesterday-summary-query";
import { todaySpan } from "../utils/summary-spans";
import { changeLabel } from "../utils/tile-labels";
import { SummaryTiles } from "../views/SummaryTiles";

/**
 * The four tiles. Today's summary is the one that must load, and once it has,
 * a failed refresh keeps the numbers shown. Without yesterday's there's no
 * change line, and without the oldest pending approval there's no age, so
 * neither failure hides the tiles.
 */
export function SummaryTilesSection() {
  // A tick leaves a request still in flight to finish, as TanStack's own
  // interval does, so a slow summary isn't asked again every tick.
  const clock = useRefreshClock(() => {
    void today.refetch({ cancelRefetch: false });
    void yesterday.refetch({ cancelRefetch: false });
  });
  const today = useTodaySummaryQuery(clock);
  const yesterday = useYesterdaySummaryQuery(clock);
  const pending = usePendingApprovalsQuery();
  // The oldest age moves each minute, apart from the spans (AURO-192 design.md, decision 6).
  const now = useMinute();
  // A reading in a later minute, on focus or refresh, asks a new span, which
  // is a new query, so its failure would lose the numbers on screen. The last
  // that answered stays, but only within its day: after midnight they'd read
  // as the new day's.
  const { from } = todaySpan(clock);
  const [shown, setShown] = useState(today.data && { from, summary: today.data });
  if (today.data !== undefined && today.data !== shown?.summary) {
    setShown({ from, summary: today.data });
  }
  const summary = today.data ?? (shown?.from === from ? shown.summary : undefined);

  if (summary === undefined) {
    return today.isPending ? (
      <Spinner label="Loading today's numbers" className="self-center" />
    ) : (
      <LoadProblem
        title={problemOf(today.error)?.title}
        denied={statusOf(today.error) === 403}
        onRetry={() => today.refetch()}
      />
    );
  }
  const { decisions, approvalsWaiting, aiInUse } = summary;
  const oldestPending = pending.hasNextPage ? undefined : pending.data?.at(-1);
  return (
    <SummaryTiles
      decisionsToday={decisions.all}
      change={yesterday.data ? changeLabel(decisions.all, yesterday.data.decisions.all) : undefined}
      blockedToday={decisions.blocked}
      waiting={approvalsWaiting}
      oldestAge={
        approvalsWaiting > 0 && oldestPending
          ? formatSpan(oldestPending.requestedAt, undefined, now)
          : undefined
      }
      aiInUse={aiInUse.apps + aiInUse.agents + aiInUse.vendorAgents}
    />
  );
}
