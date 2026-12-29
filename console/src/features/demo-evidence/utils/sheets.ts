import {
  itemStatusLabels,
  kindLabels,
  requestStatusLabels,
} from "../../../shared/constants/access-labels";
import { trailEntryLabels, trailResultLabels } from "../../../shared/constants/trail-labels";
import { modelCountries } from "../../../shared/services/demo/policy-library";
import { ruleText } from "../../../shared/services/demo/policy-rules";
import { rulesVersionAt } from "../../../shared/services/demo/trail";
import { recordId } from "../../../shared/services/demo/trail-records";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import type { Cell, Sheet } from "../../../shared/services/files/xlsx";
import { organization, type PackContents, policyNameOf } from "./report";

/** A tab of evidence.xlsx, with what it holds. */
export type EvidenceSheet = Sheet & { about: string };

const time = (iso: string) => iso.slice(0, 19).replace("T", " ");

/** Names a request the same way on the Decisions and Approvals tabs. */
const approvalId = ({ approval }: TrailRecord) =>
  approval ? `A-${recordId(approval.askedAt).slice(0, 6)}` : "";

/** The seven tabs of evidence.xlsx, which evidence.json holds too. */
export function sheetsOf(contents: PackContents): EvidenceSheet[] {
  const { pack, records, counts, approvals, policies, changes, items, gaps } = contents;
  const names = new Map(pack.policies.map((policy) => [policy.id, policy.name]));
  const about: Cell[][] = [
    ["Organization", organization],
    ["Period", `${pack.from} to ${pack.to}`],
    ["Policy", policyNameOf(pack)],
    ["Created", `${pack.createdAt.slice(0, 10)} by ${pack.createdBy}`],
    ["Times", "UTC"],
    ["Rows on the Decisions tab", records.length],
    ["Actions counted", counts.all],
    ["Note", "Example data, all made up"],
  ];
  return [
    { name: "About", about: "What this file covers", columns: ["Item", "Value"], rows: about },
    {
      name: "Decisions",
      about: `Every record in Auro's log for the period${pack.policy ? " that this policy decided" : ""}`,
      columns: [
        "ID",
        "Time",
        "Source",
        "Agent",
        "For",
        "Action",
        "On",
        "Data",
        "Result",
        "Policy",
        "Reason",
        "Rules version",
        "Counted",
        "Approval",
      ],
      rows: records.map((record) => [
        record.id,
        time(record.at),
        trailEntryLabels[record.entry],
        record.agent ?? "",
        record.person ?? "",
        record.did,
        record.on ?? "",
        record.data ?? "",
        trailResultLabels[record.result],
        (record.policyId && names.get(record.policyId)) ?? "",
        record.reason,
        rulesVersionAt(pack.policies, record.at),
        record.isRepeat ? "No, same action" : "Yes",
        approvalId(record),
      ]),
    },
    {
      name: "Approvals",
      about: "Every request to a person",
      columns: ["Approval", "Asked", "Agent", "Action", "Answer", "Decided by", "Answered"],
      rows: approvals.map((record) => [
        approvalId(record),
        time(record.at),
        record.agent ?? "",
        record.did,
        record.approval ? requestStatusLabels[record.approval.status] : "",
        record.approval?.by ?? "",
        record.approval?.by && record.approval.at ? time(record.approval.at) : "",
      ]),
    },
    {
      name: "Policies",
      about: pack.policy
        ? "This policy, one row for each rule"
        : "On when this pack was made, one row for each rule",
      columns: ["Policy", "Rule", "Version", "Last changed", "Law"],
      rows: policies.flatMap((policy) =>
        policy.rules.map((rule) => [
          policy.name,
          ruleText(rule, policy),
          policy.version,
          policy.history[0]?.at.slice(0, 10) ?? "",
          policy.law ?? "",
        ]),
      ),
    },
    {
      name: "Policy changes",
      about: "Every change to a policy in the period",
      columns: ["When", "Policy", "Change", "Changed by", "Why"],
      rows: changes.map((change) => [
        time(change.at),
        change.policy,
        change.what,
        change.who,
        change.why ?? "",
      ]),
    },
    {
      name: "AI inventory",
      about: "Agents, MCP servers and models",
      columns: ["Name", "Type", "Platform", "Owner", "Status", "Last reviewed", "Hosted in"],
      rows: [
        ...items.map((item) => [
          item.name,
          kindLabels[item.kind],
          item.platform,
          item.owner ?? "",
          itemStatusLabels[item.status],
          item.lastReviewed?.slice(0, 10) ?? "",
          item.connection?.country ?? "",
        ]),
        ...Object.entries(modelCountries).map(([model, country]) => [
          model,
          "Model",
          "",
          "",
          "",
          "",
          country,
        ]),
      ],
    },
    {
      name: "Gaps",
      about: "Open when this pack was made",
      columns: ["Gap", "Detail"],
      rows: gaps.map((gap) => [gap.title, gap.detail]),
    },
  ];
}

const keyOf = (name: string) => name.toLowerCase().replace(/[^a-z0-9]+/g, "_");

/** The tabs as JSON lists, with the first rows only when `few` is given. */
export function jsonOf(sheets: EvidenceSheet[], few?: number) {
  const lists = sheets.map(({ name, columns, rows }) => {
    if (name === "About") {
      return [
        keyOf(name),
        Object.fromEntries(rows.map(([item, value]) => [keyOf(String(item)), value])),
      ];
    }
    const list = rows
      .slice(0, few)
      .map((row) =>
        Object.fromEntries(columns.map((column, index) => [keyOf(column), row[index] || null])),
      );
    return [keyOf(name), list];
  });
  return `${JSON.stringify(Object.fromEntries(lists), null, 2)}\n`;
}
