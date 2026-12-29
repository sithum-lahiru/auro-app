import { canDecideRequest } from "../../../shared/services/access/access-rules";
import type { AccessItem, AccessState, Actor } from "../../../shared/services/access/access-types";
import { countResults } from "../../../shared/services/demo/pack-summary";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatSpan } from "../../../shared/utils/format";

/** The numbers on the Overview, from the same records the other pages list. */
export function summaryOf(
  { access, trail }: { access: AccessState; trail: TrailRecord[] },
  actor: Actor,
  now: number,
) {
  const midnight = new Date(now);
  midnight.setHours(0, 0, 0, 0);
  const today = countResults(trail.filter((record) => record.at >= midnight.toISOString()));
  const count = (status: AccessItem["status"], isServer: boolean) =>
    access.items.filter(
      (item) => item.status === status && (item.kind === "mcp_server") === isServer,
    ).length;
  const waiting = access.requests.filter((request) => request.status === "waiting");
  const oldest = waiting.map((request) => request.askedAt).sort()[0];
  return {
    today,
    agents: count("active", false),
    servers: count("active", true),
    blockedItems: access.items.filter((item) => item.status === "blocked").length,
    waiting: waiting.length,
    oldest: oldest ? formatSpan(oldest, undefined, now) : undefined,
    toDecide: waiting.filter((request) => canDecideRequest(request, actor, new Date(now))).length,
    toReview: access.items.filter((item) => item.status === "new").length,
  };
}

export type OverviewSummary = ReturnType<typeof summaryOf>;
