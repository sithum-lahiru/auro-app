import { packText } from "../../utils/pack-label";
import type { AccessItem, AccessState, HistoryEntry } from "../access/access-types";
import type { DemoRecords } from "./demo-service";
import type { DemoPolicy } from "./policy-types";
import { askedFirst, newestFirst, recordId } from "./trail-records";
import type { TrailRecord } from "./trail-types";

// Puts the records together: what agents did, and every change a person made on
// Access Control, Policies and Evidence.

const changed = { entry: "console", result: "changed" } as const;

/** A history line as an action on something: "Approved an agent". */
function changeText({ what }: HistoryEntry, item: AccessItem) {
  const thing = item.kind === "mcp_server" ? "an MCP server" : "an agent";
  return what.replace(/^(Approved|Blocked|Unblocked|Rejected)/, `$1 ${thing}`);
}

function itemChanges({ items }: AccessState): TrailRecord[] {
  return items.flatMap((item) =>
    item.history
      .filter((entry) => entry.who !== "Auro")
      .map((entry) => ({
        ...changed,
        id: recordId(`${item.id}-${entry.at}-${entry.what}`),
        at: entry.at,
        person: entry.who,
        did: changeText(entry, item),
        on: item.name,
        reason: entry.why ?? "",
        link: { to: "item", id: item.id },
      })),
  );
}

/** Access Control's requests: the agent asking, the person answering, and the agent going ahead. */
function requestRecords({ requests }: AccessState): TrailRecord[] {
  return requests.flatMap((request) => {
    const link = { to: "request", id: request.id } as const;
    const answer = request.history.find(({ what }) => /^(Approved|Denied|Expired)/.test(what));
    const used = request.history.find(({ what }) => what.startsWith("Used"));
    const asking = {
      ...askedFirst,
      agent: request.agent,
      did: request.tool,
      on: request.server,
      link,
      approval: {
        status: request.status,
        askedAt: request.askedAt,
        requestId: request.id,
        ...(answer ? { at: answer.at } : {}),
        ...(request.decidedBy ? { by: request.decidedBy } : {}),
      },
    } satisfies Partial<TrailRecord>;
    const records: TrailRecord[] = [
      { ...asking, id: recordId(`${request.id}-${request.askedAt}`), at: request.askedAt },
    ];
    if (answer && request.decidedBy) {
      records.push({
        ...changed,
        id: recordId(`${request.id}-${answer.at}`),
        at: answer.at,
        person: request.decidedBy,
        did: `${request.status === "approved" ? "Approved" : "Denied"} a request`,
        on: `${request.tool}, ${request.server}`,
        reason: answer.why ?? "",
        link,
      });
    }
    if (used) {
      records.push({
        ...asking,
        id: recordId(`${request.id}-${used.at}-used`),
        at: used.at,
        result: "allowed",
        reason: `Approved by ${request.decidedBy ?? "a person"}`,
        isRepeat: true,
      });
    }
    return records;
  });
}

/** The answers to older requests, which only the actions remember. */
function pastAnswers(actions: TrailRecord[]): TrailRecord[] {
  return actions.flatMap(({ id, did, on, result, approval }) =>
    result === "pending" && approval?.by && approval.at
      ? [
          {
            ...changed,
            id: recordId(`${id}-answer`),
            at: approval.at,
            person: approval.by,
            did: `${approval.status === "approved" ? "Approved" : "Denied"} a request`,
            on: `${did}, ${on}`,
            reason: "",
          },
        ]
      : [],
  );
}

function policyChanges({ policies }: DemoRecords): TrailRecord[] {
  const words: [RegExp, string][] = [
    [/^Switched (on|off)$/, "Switched $1 a policy"],
    [/^Added /, "Added a policy "],
    [/^Changed$/, "Changed a policy"],
    [/^Changed to /, "Changed a policy to "],
    [/^Changed who it applies to$/, "Changed who a policy applies to"],
  ];
  return policies.flatMap((policy) =>
    policy.history.map((change) => ({
      ...changed,
      id: recordId(`${policy.id}-${change.id}`),
      at: change.at,
      person: change.who,
      did: words.reduce((text, [from, to]) => text.replace(from, to), change.what),
      on: policy.name,
      reason: change.why ?? "",
      ...(change.diff ? { diff: change.diff } : {}),
      link: { to: "policy", id: policy.id },
    })),
  );
}

function packRecords({ packs }: DemoRecords): TrailRecord[] {
  return packs.map((pack) => ({
    ...changed,
    id: recordId(`${pack.id}-${pack.createdAt}`),
    at: pack.createdAt,
    person: pack.createdBy,
    did: "Created an evidence pack",
    on: packText(pack),
    reason: pack.status === "failed" ? "It failed. Auro couldn't read the whole log." : "",
    ...(pack.status === "ready" ? { link: { to: "pack", id: pack.id } } : {}),
  }));
}

function eventRecords({ events }: DemoRecords): TrailRecord[] {
  return events.map((event, index) => ({
    ...changed,
    id: recordId(`event-${events.length - index}-${event.at}`),
    at: event.at,
    person: event.who,
    did: event.did,
    on: event.on,
    reason: event.why ?? "",
    ...(event.link ? { link: event.link } : {}),
  }));
}

/** Every record Auro has, newest first. */
export function trailOf(demo: DemoRecords, access: AccessState): TrailRecord[] {
  return [
    ...demo.actions,
    ...requestRecords(access),
    ...pastAnswers(demo.actions),
    ...itemChanges(access),
    ...policyChanges(demo),
    ...packRecords(demo),
    ...eventRecords(demo),
  ].sort(newestFirst);
}

/** The records of what AI did, without people's changes. */
export const isAction = (record: TrailRecord) => record.result !== "changed";

/** Names the rules in force at a time. Any change to a policy makes a new version. */
export function rulesVersionAt(policies: DemoPolicy[], at: string) {
  const last = policies
    .flatMap((policy) => policy.history)
    .filter((change) => change.at <= at)
    .sort(newestFirst)[0];
  return recordId(last ? `rules-${last.id}` : "rules").slice(0, 7);
}
