import { requestStatusLabels } from "../../../shared/constants/access-labels";
import { trailEntryLabels, trailResultLabels } from "../../../shared/constants/trail-labels";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import { rulesVersionAt } from "../../../shared/services/demo/trail";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { xlsxOf, xlsxType } from "../../../shared/services/files/xlsx";
import { csvText, saveBlob, saveText } from "../../../shared/utils/save-file";

export const TrailFormat = { csv: "csv", excel: "xlsx" } as const;
export type TrailFormat = (typeof TrailFormat)[keyof typeof TrailFormat];

const columns = [
  "ID",
  "Time (UTC)",
  "Agent",
  "Person",
  "Action taken",
  "On",
  "Data",
  "Entry point",
  "Result",
  "Answer",
  "Policy",
  "Reason",
  "Rules version",
];

/** The records as rows of text, with the times an auditor can compare across offices. */
export function trailRows(records: TrailRecord[], policies: DemoPolicy[]) {
  const names = new Map(policies.map((policy) => [policy.id, policy.name]));
  return records.map((record) => [
    record.id,
    record.at.slice(0, 19).replace("T", " "),
    record.agent ?? "",
    record.person ?? "",
    record.did,
    record.on ?? "",
    record.data ?? "",
    trailEntryLabels[record.entry],
    trailResultLabels[record.result],
    record.approval ? requestStatusLabels[record.approval.status] : "",
    (record.policyId && names.get(record.policyId)) ?? "",
    record.reason,
    rulesVersionAt(policies, record.at),
  ]);
}

/** Saves the listed records as a file, and returns its name. */
export async function saveTrail(
  format: TrailFormat,
  records: TrailRecord[],
  policies: DemoPolicy[],
) {
  const now = new Date();
  const name = `audit-trail-${now.toISOString().slice(0, 10)}.${format}`;
  const rows = trailRows(records, policies);
  if (format === TrailFormat.csv) {
    saveText(name, csvText([columns, ...rows]), "text/csv");
  } else {
    const file = await xlsxOf([{ name: "Audit Trail", columns, rows }], now);
    saveBlob(name, new Blob([file], { type: xlsxType }));
  }
  return name;
}
