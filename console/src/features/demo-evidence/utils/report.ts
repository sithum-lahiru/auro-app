import {
  itemStatusLabels,
  kindLabels,
  requestStatusLabels,
} from "../../../shared/constants/access-labels";
import { trailEntryLabels, trailResultLabels } from "../../../shared/constants/trail-labels";
import { modeLabels } from "../../../shared/services/demo/demo-service";
import {
  countResults,
  type Gap,
  packGaps,
  packRecords,
  type ResultCounts,
} from "../../../shared/services/demo/pack-summary";
import { modelCountries } from "../../../shared/services/demo/policy-library";
import { coveredAgents, ruleText } from "../../../shared/services/demo/policy-rules";
import { newestFirst } from "../../../shared/services/demo/trail-records";
import {
  type DemoPack,
  TrailEntry,
  type TrailRecord,
} from "../../../shared/services/demo/trail-types";
import { formatDate, formatMonth, formatSpan } from "../../../shared/utils/format";
import { countOf } from "../../../shared/utils/plural";

// The report as data. The page and the PDF both draw it, so they can't differ.

export type Block =
  | { kind: "text"; text: string; isNote?: boolean }
  | { kind: "heading"; text: string }
  | { kind: "stats"; items: { value: number; label: string }[] }
  | { kind: "table"; label: string; columns: string[]; rows: string[][]; numbers?: number[] }
  | { kind: "bars"; months: MonthCounts[] }
  | { kind: "gaps"; gaps: Gap[] }
  | { kind: "steps"; steps: string[] };

export type MonthCounts = { label: string; blocked: number; flagged: number; pending: number };
export type Section = { title: string; blocks: Block[] };
export type Report = { pack: DemoPack; gapCount: number; sections: Section[] };

export const organization = "Northwind Housing Agency";
export const policyNameOf = (pack: DemoPack) => pack.policy?.name ?? "All policies";

/** What the top of the report says about the pack, on the page and in the PDF. */
export const factsOf = (pack: DemoPack): [label: string, value: string][] => [
  ["From", formatDate(pack.from)],
  ["To", formatDate(pack.to)],
  ["Policy", policyNameOf(pack)],
  ["Created", formatDate(pack.createdAt)],
  ["Created by", pack.createdBy],
  ["Times", "UTC"],
];

const number = (value: number) => value.toLocaleString("en");
const day = (iso: string) => formatDate(iso);
const text = (value: string, isNote = false): Block => ({
  kind: "text",
  text: value,
  ...(isNote ? { isNote } : {}),
});

/** Everything the report and the files are worked out from. */
export function contentsOf(pack: DemoPack, trail: TrailRecord[]) {
  const records = packRecords(pack, trail);
  const agents = pack.policy
    ? pack.policies
        .filter((policy) => policy.id === pack.policy?.id)
        .flatMap((policy) => coveredAgents(policy, pack.items))
    : undefined;
  return {
    pack,
    records,
    counts: countResults(records),
    /** Every action in the period, whichever policy decided it. */
    allCounts: countResults(packRecords({ ...pack, policy: undefined }, trail)),
    gaps: packGaps(pack, records),
    approvals: records.filter((record) => record.result === "pending"),
    policies: pack.policies.filter((policy) =>
      pack.policy ? policy.id === pack.policy.id : policy.mode === "on",
    ),
    changes: pack.policies
      .filter((policy) => !pack.policy || policy.id === pack.policy.id)
      .flatMap((policy) => policy.history.map((change) => ({ ...change, policy: policy.name })))
      .filter(({ at }) => at.slice(0, 10) >= pack.from && at.slice(0, 10) <= pack.to)
      .sort(newestFirst),
    // A pack for one policy lists only the agents it applies to.
    items: agents ? pack.items.filter((item) => agents.includes(item.name)) : pack.items,
  };
}
export type PackContents = ReturnType<typeof contentsOf>;

function summary({ pack, counts, allCounts, gaps }: PackContents): Block[] {
  const when =
    pack.from === pack.to ? `On ${day(pack.from)}` : `From ${day(pack.from)} to ${day(pack.to)}`;
  const did = `It blocked ${number(counts.blocked)}, flagged ${number(counts.flagged)} and sent ${number(counts.pending)} for approval.`;
  const opening = !pack.policy
    ? `${when}, Auro recorded ${countOf(counts.all, "AI action")}. ${did}`
    : counts.all > 0
      ? `${when}, ${pack.policy.name} acted on ${countOf(counts.all, "AI action")}, out of ${number(allCounts.all)} that Auro recorded. ${did}`
      : `${when}, ${pack.policy.name} did not block, flag or ask about any of the ${number(allCounts.all)} AI actions Auro recorded.`;
  return [
    text(opening),
    {
      kind: "stats",
      items: [
        { value: counts.all, label: pack.policy ? "Actions by this policy" : "Actions recorded" },
        { value: counts.blocked, label: "Blocked" },
        { value: counts.flagged, label: "Flagged" },
        { value: counts.pending, label: "Sent for approval" },
      ],
    },
    text(
      gaps.length > 0
        ? `There ${gaps.length === 1 ? "is" : "are"} ${countOf(gaps.length, "gap")} to know about, in section 7.`
        : "Auro found no gaps.",
    ),
  ];
}

function coverage({ pack }: PackContents): Block[] {
  return [
    {
      kind: "table",
      label: "What this covers",
      columns: ["Source", "Covered", "What that means"],
      rows: [
        [
          trailEntryLabels.gateway,
          "Yes",
          "Auro checks every call before it happens, and can stop it.",
        ],
        [
          trailEntryLabels.hook,
          "Yes",
          "Auro sees the action in the vendor's product as it happens.",
        ],
        [
          trailEntryLabels.connect,
          "Yes",
          "Auro reads the vendor's log after it happens, so it can flag an action but not stop it.",
        ],
        ["Other AI tools", "No", "Auro does not see these."],
      ],
    },
    ...(pack.policy
      ? [
          text(
            `This pack covers one policy, ${pack.policy.name}. It holds the actions that policy blocked, flagged or sent for approval. For everything else, use a pack for all policies.`,
          ),
        ]
      : []),
    text(
      `All times are UTC. Activity that reached Auro after ${day(pack.createdAt)} is not in this pack.`,
    ),
  ];
}

function monthsOf({ pack, records }: PackContents): MonthCounts[] {
  const months = new Map<string, TrailRecord[]>();
  for (let month = pack.from.slice(0, 7); month <= pack.to.slice(0, 7); ) {
    months.set(month, []);
    const next = new Date(`${month}-01`);
    next.setUTCMonth(next.getUTCMonth() + 1);
    month = next.toISOString().slice(0, 7);
  }
  for (const record of records) months.get(record.at.slice(0, 7))?.push(record);
  return Array.from(months, ([month, inMonth]) => {
    const { blocked, flagged, pending } = countResults(inMonth);
    return { label: formatMonth(`${month}-01`), blocked, flagged, pending };
  });
}

function happened(contents: PackContents): Block[] {
  const { pack, records, counts } = contents;
  const sources = [TrailEntry.gateway, TrailEntry.hook, TrailEntry.connect];
  const row = (label: string, { allowed, blocked, flagged, pending, all }: ResultCounts) => [
    label,
    ...(pack.policy ? [] : [number(allowed)]),
    ...[blocked, flagged, pending, all].map(number),
  ];
  const months = monthsOf(contents);
  const examples = records
    .filter((record) => record.result !== "allowed" && !record.isRepeat)
    .slice(0, 5);
  return [
    {
      kind: "table",
      label: "Actions by source",
      columns: [
        "Source",
        ...(pack.policy ? [] : ["Allowed"]),
        "Blocked",
        "Flagged",
        "Sent for approval",
        "Total",
      ],
      numbers: pack.policy ? [1, 2, 3, 4] : [1, 2, 3, 4, 5],
      rows: [
        ...sources.map((entry) =>
          row(trailEntryLabels[entry], countResults(records.filter((one) => one.entry === entry))),
        ),
        row("Total", counts),
      ],
    },
    text(
      "Each action counts once. One that a person approved counts under Sent for approval.",
      true,
    ),
    ...(months.length > 1
      ? [
          { kind: "heading" as const, text: "Blocked, flagged or sent for approval, by month" },
          { kind: "bars" as const, months },
        ]
      : []),
    ...(examples.length > 0
      ? [
          { kind: "heading" as const, text: "Examples" },
          {
            kind: "table" as const,
            label: "Examples",
            columns: ["When", "Agent", "For", "Action", "Result", "Why"],
            rows: examples.map((record) => [
              day(record.at),
              record.agent ?? "",
              record.person ?? "Itself",
              record.did,
              trailResultLabels[record.result],
              record.reason,
            ]),
          },
        ]
      : []),
    text(
      "Every action is in evidence.xlsx, on the Decisions tab, and in evidence.json. A person shows as an ID where Auro does not have their name.",
      true,
    ),
  ];
}

function approvalsSection({ pack, approvals }: PackContents): Block[] {
  if (approvals.length === 0) {
    return [
      text(
        pack.policy
          ? "This policy sent nothing to a person in this period."
          : "No action needed a person in this period.",
      ),
    ];
  }
  const count = (status: string) =>
    approvals.filter(({ approval }) => approval?.status === status).length;
  return [
    text(
      `${countOf(approvals.length, "action")} waited for a person: ${count("approved")} approved, ${count("denied")} denied, ${count("expired")} expired. An expired request is refused.`,
    ),
    {
      kind: "table",
      label: "Approvals",
      columns: ["Asked", "Agent", "Action", "Answer", "Decided by", "Took"],
      rows: approvals
        .slice(0, 5)
        .map(({ at, agent, did, approval }) => [
          day(at),
          agent ?? "",
          did,
          approval ? requestStatusLabels[approval.status] : "",
          approval?.by ?? "Nobody",
          approval?.by && approval.at ? formatSpan(at, approval.at) : "",
        ]),
    },
    ...(approvals.length > 5
      ? [
          text(
            `The latest 5. All ${approvals.length} are in evidence.xlsx, on the Approvals tab.`,
            true,
          ),
        ]
      : []),
  ];
}

function policiesSection({ pack, policies, changes }: PackContents): Block[] {
  const [first] = policies;
  const intro = pack.policy
    ? `This policy was ${first ? modeLabels[first.mode] : "not in Auro"} when this pack was made, ${day(pack.createdAt)}.`
    : `The policies that were on when this pack was made, ${day(pack.createdAt)}.`;
  return [
    ...(policies.length > 0
      ? [
          text(intro),
          {
            kind: "table" as const,
            label: "Policies",
            columns: ["Policy", "Rules", "Version", "Last changed", "Law"],
            rows: policies.map((policy) => [
              policy.name,
              policy.rules.map((rule) => ruleText(rule, policy)).join("\n"),
              String(policy.version),
              policy.history[0] ? day(policy.history[0].at) : "",
              policy.law ?? "None named",
            ]),
          },
          text(`Naming a law does not mean ${organization} complies with it.`, true),
        ]
      : [
          text(
            `No policy was on when this pack was made, ${day(pack.createdAt)}. Access Control decided what each agent could use.`,
          ),
        ]),
    { kind: "heading", text: "Changes to the policies in this period" },
    changes.length > 0
      ? {
          kind: "table",
          label: "Changes to the policies in this period",
          columns: ["When", "Policy", "Change", "Changed by", "Why"],
          rows: changes.map((change) => [
            day(change.at),
            change.policy,
            change.what,
            change.who,
            change.why ?? "",
          ]),
        }
      : text("No policy changed in this period."),
  ];
}

function inventorySection({ pack, items }: PackContents): Block[] {
  const servers = items.filter((item) => item.kind === "mcp_server").length;
  const models = Object.entries(modelCountries);
  return [
    text(
      `${countOf(items.length - servers, "agent")}, ${countOf(servers, "MCP server")} and ${countOf(models.length, "model")}, as of ${day(pack.createdAt)}.${pack.policy ? " Only agents this policy applies to are listed." : ""}`,
    ),
    {
      kind: "table",
      label: "AI inventory",
      columns: ["Name", "Type", "Platform", "Owner", "Status", "Last reviewed"],
      rows: items.map((item) => [
        item.name,
        kindLabels[item.kind],
        item.platform,
        item.owner ? `${item.owner}${item.ownerHasLeft ? " (has left)" : ""}` : "Not set",
        itemStatusLabels[item.status],
        item.lastReviewed ? day(item.lastReviewed) : "Not yet",
      ]),
    },
    { kind: "heading", text: "Models" },
    {
      kind: "table",
      label: "Models",
      columns: ["Model", "Hosted in"],
      rows: models.map(([model, country]) => [model, country]),
    },
  ];
}

function checking({ pack, records, counts }: PackContents): Block[] {
  const again = records.length - counts.all;
  const more =
    again > 0
      ? ` The other ${countOf(again, "row")} ${again === 1 ? "is" : "are"} the agent going ahead after a yes, which is a second record of the same action.`
      : "";
  return [
    {
      kind: "steps",
      steps: [
        `Count the rows on the Decisions tab of evidence.xlsx. There should be ${number(records.length)}, the same as in Auro's log${pack.policy ? " for this policy" : ""}.`,
        `Filter Counted to Yes. There should be ${number(counts.all)}, the number in this report.${more}`,
        "Pick any row and search for its ID in Audit Trail. Then pick one there and find it here.",
        "Compare each file's fingerprint with the one in manifest.json. If a file was changed, they differ.",
      ],
    },
  ];
}

export function reportOf(contents: PackContents): Report {
  const { pack, gaps } = contents;
  return {
    pack,
    gapCount: gaps.length,
    sections: [
      { title: "Summary", blocks: summary(contents) },
      { title: "What this covers", blocks: coverage(contents) },
      { title: "What happened", blocks: happened(contents) },
      { title: "Approvals", blocks: approvalsSection(contents) },
      { title: "Policies", blocks: policiesSection(contents) },
      { title: "AI inventory", blocks: inventorySection(contents) },
      {
        title: "Gaps",
        blocks:
          gaps.length > 0
            ? [
                text(`Open as of ${day(pack.createdAt)}.`),
                { kind: "gaps", gaps },
                text(
                  "A pack never changes once it is made. Fix a gap, then create a new pack.",
                  true,
                ),
              ]
            : [text("None found.")],
      },
      { title: "How to check this", blocks: checking(contents) },
    ],
  };
}
