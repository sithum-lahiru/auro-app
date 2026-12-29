import type { TrailRecord } from "./trail-types";

// Made-up AI actions for the fictional Northwind Housing Agency. A day always
// gives the same records, so an evidence pack made twice holds the same ones.

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

/** How far back the records go: far enough for the oldest pack. */
export const daysKept = 215;

/** Before this many days ago, the requests are made up here. Later ones are Access Control's. */
const daysOfRequests = 9;

/** 32 bits from a text, by FNV-1a. */
export function hashOf(text: string) {
  let hash = 0x811c9dc5;
  for (let index = 0; index < text.length; index += 1) {
    hash = Math.imul(hash ^ text.charCodeAt(index), 0x01000193);
  }
  return hash >>> 0;
}

/** A record's id: 8 hex characters. */
export const recordId = (seed: string) => hashOf(seed).toString(16).padStart(8, "0");

/** Numbers from 0 to 1 that a seed always gives in the same order (mulberry32). */
function randomFrom(seed: string) {
  let state = hashOf(seed);
  return () => {
    state = (state + 0x6d2b79f5) | 0;
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state);
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed;
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 2 ** 32;
  };
}

type Template = Omit<TrailRecord, "id" | "at">;
type Weighted = [weight: number, template: Template];

const staff = ["Laura Bennett", "Sam Oakley", "Adam Miller", "Jordan Blake"];
// Microsoft's feed gives an ID, not a name.
const strangers = ["ID 3f9a71c2", "ID b02e5d18", "ID 7d44c0ea", "ID 91c6f3b7", "ID 58ad20fe"];

const byAccess = "Allowed in Access Control";
const gateway = { entry: "gateway", result: "allowed", reason: byAccess } as const;
const feed = { entry: "connect", result: "allowed", reason: "No policy flagged it" } as const;

const everyday: Weighted[] = [
  [
    22,
    {
      ...gateway,
      agent: "Intake agent",
      did: "Search cases",
      on: "Case system",
      data: "Personal info",
    },
  ],
  [14, { ...gateway, agent: "Intake agent", did: "Use Model Y", data: "Internal" }],
  [
    10,
    {
      ...gateway,
      agent: "Repairs triage",
      did: "Search homes",
      on: "Housing register",
      data: "Internal",
    },
  ],
  [6, { ...gateway, agent: "Repairs triage", did: "Use Model Y", data: "Internal" }],
  [
    24,
    {
      ...feed,
      agent: "Microsoft 365 Copilot",
      did: "Read a document",
      on: "Tenant handbook",
      data: "Public",
    },
  ],
  [
    12,
    {
      ...feed,
      entry: "hook",
      agent: "Waitlist letter drafter",
      did: "Read a template",
      on: "Letter templates",
      data: "Internal",
    },
  ],
  [10, { ...feed, agent: "Claude", did: "Read a document", on: "Tenant handbook", data: "Public" }],
];
const everydayWeight = everyday.reduce((sum, [weight]) => sum + weight, 0);

const flagged: Template = {
  entry: "connect",
  agent: "Applicant helper",
  did: "Read a document",
  on: "Applicant files",
  data: "Personal info",
  result: "flagged",
  reason: "A vendor agent may not read sources that hold personal information",
  policyId: "privacy-act-starter",
};
const wrongModel: Template = {
  entry: "gateway",
  agent: "Repairs triage",
  did: "Use Model Z",
  data: "Internal",
  result: "blocked",
  reason: "Model Z is not an approved model",
  policyId: "approved-models",
};
const unknownAgent = (agent: string): Template => ({
  entry: "gateway",
  agent,
  did: "Search homes",
  on: "Housing register",
  data: "Internal",
  result: "blocked",
  reason: "Auro does not know this agent",
});
const askedFirst: Template = {
  entry: "gateway",
  agent: "Intake agent",
  // Not someone who approves, so nobody answers a request made for them.
  person: "Sam Oakley",
  did: "Update a case",
  on: "Case system",
  data: "Personal info",
  result: "pending",
  reason: "A person approves before an agent changes a case",
  policyId: "case-updates-need-approval",
};

export { askedFirst };

function pickFrom<T>(list: readonly T[], random: () => number): T {
  // The index is always inside a list that isn't empty.
  return list[Math.floor(random() * list.length)] as T;
}

function pickEveryday(random: () => number): Template {
  let left = random() * everydayWeight;
  for (const [weight, template] of everyday) {
    left -= weight;
    if (left < 0) return template;
  }
  return pickFrom(everyday, random)[1];
}

/** Whoever the action was for. Repairs triage works on its own. */
function personFor({ agent }: Template, random: () => number) {
  if (agent === "Microsoft 365 Copilot") return pickFrom(strangers, random);
  if (agent === "Repairs triage") return undefined;
  return pickFrom(staff, random);
}

/** A past request, and the agent going ahead when the answer was yes. */
function pastRequest(at: number, random: () => number, seed: string): TrailRecord[] {
  const askedAt = new Date(at).toISOString();
  const chance = random();
  const status = chance < 0.72 ? "approved" : chance < 0.9 ? "denied" : "expired";
  const answeredAt = at + (status === "expired" ? day : (4 + random() * 150) * minute);
  const by = pickFrom(["Laura Bennett", "Jordan Blake", "Megan Carter"], random);
  const approval = {
    status,
    askedAt,
    at: new Date(answeredAt).toISOString(),
    ...(status === "expired" ? {} : { by }),
  } as const;
  const asked: TrailRecord = {
    ...askedFirst,
    id: recordId(`${seed}-asked`),
    at: askedAt,
    approval,
  };
  if (status !== "approved") return [asked];
  return [
    asked,
    {
      ...askedFirst,
      id: recordId(`${seed}-used`),
      at: new Date(answeredAt + 2 * minute).toISOString(),
      result: "allowed",
      reason: `Approved by ${by}`,
      approval,
      isRepeat: true,
    },
  ];
}

/** One day's records. `daysAgo` decides which agents Auro had met by then. */
function recordsOn(midnight: Date, daysAgo: number): TrailRecord[] {
  const seed = `${midnight.getFullYear()}-${midnight.getMonth()}-${midnight.getDate()}`;
  const random = randomFrom(seed);
  const isWeekend = midnight.getDay() % 6 === 0;
  // Mostly in working hours, with a fifth at any time, as agents run at night too.
  const time = () =>
    midnight.getTime() + (random() < 0.2 ? random() * 24 : 7 + random() * 11.5) * hour;
  const records: TrailRecord[] = [];
  const add = (template: Template, person?: string) => {
    const id = recordId(`${seed}-${records.length}`);
    records.push({
      ...template,
      id,
      at: new Date(time()).toISOString(),
      ...(person ? { person } : {}),
    });
  };

  const count = Math.round((isWeekend ? 22 : 88) + random() * 24);
  for (let index = 0; index < count; index += 1) {
    const template = pickEveryday(random);
    add(template, personFor(template, random));
  }
  if (random() < 0.3) add(flagged, pickFrom(staff, random));
  if (random() < 0.35) add(wrongModel);
  if (daysAgo < 9 && random() < 0.85) add(unknownAgent("doc-scan-client"));
  if (daysAgo < 4) add(unknownAgent("parking-permit-bot"));
  if (daysAgo >= daysOfRequests && !isWeekend && random() < 0.4) {
    records.push(...pastRequest(time(), random, seed));
  }
  return records;
}

export const newestFirst = (a: { at: string }, b: { at: string }) =>
  a.at < b.at ? 1 : a.at > b.at ? -1 : 0;

/** Every action up to now, newest first. */
export function madeUpActions(now = Date.now()): TrailRecord[] {
  const until = new Date(now).toISOString();
  const records: TrailRecord[] = [];
  for (let daysAgo = 0; daysAgo <= daysKept; daysAgo += 1) {
    const midnight = new Date(now);
    midnight.setHours(0, 0, 0, 0);
    midnight.setDate(midnight.getDate() - daysAgo);
    records.push(...recordsOn(midnight, daysAgo));
  }
  return records.filter((record) => record.at <= until).sort(newestFirst);
}
