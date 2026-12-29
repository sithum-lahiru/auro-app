import type { AccessState } from "../access/access-types";
import { demoService } from "./demo-service";
import { isAction, trailOf } from "./trail";

/** One use of an agent or MCP server. The agent acted on its own when there's no person. */
export type Use = { at: string; person?: string; isRefused: boolean };

const month = 30 * 24 * 60 * 60_000;

/** The uses of each item in the last 30 days, newest first, by its id. They're Audit Trail's records. */
export async function loadUses(access: AccessState, now = Date.now()) {
  const since = new Date(now - month).toISOString();
  const recent = trailOf(await demoService().load(), access).filter(
    // An action that was asked about first has two records, and is one use.
    (record) => isAction(record) && record.at >= since && !record.isRepeat,
  );
  return new Map(
    access.items.map((item): [string, Use[]] => [
      item.id,
      recent
        .filter((record) => (item.connection ? record.on : record.agent) === item.name)
        .map(({ at, person, result }) => ({
          at,
          ...(person ? { person } : {}),
          isRefused: result === "blocked",
        })),
    ]),
  );
}
