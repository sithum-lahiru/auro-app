import { itemStatusLabels, kindLabels } from "../../../shared/constants/access-labels";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatTime } from "../../../shared/utils/format";
import { reviewText } from "../../../shared/utils/review";
import { csvText, saveText } from "../../../shared/utils/save-file";
import { canReach, modelOf } from "./describe";

export const ExportFormat = { csv: "csv", markdown: "md" } as const;
export type ExportFormat = (typeof ExportFormat)[keyof typeof ExportFormat];

const headings = [
  "Name",
  "Type",
  "Platform",
  "Status",
  "Owner",
  "Created by",
  "Can reach",
  "Model",
  "Review",
  "Last used",
  "Users, last 30 days",
];

function cellsOf(item: AccessItem, items: AccessItem[]) {
  return [
    item.name,
    kindLabels[item.kind],
    item.platform,
    itemStatusLabels[item.status],
    item.owner ?? "Not set",
    item.createdBy,
    canReach(item, items),
    modelOf(item),
    reviewText(item),
    item.usage ? formatTime(item.usage.lastAt) : "Not used yet",
    String(item.usage?.people ?? 0),
  ];
}

const markdownCell = (text: string) => text.replace(/[\\|]/g, "\\$&").replace(/\s+/g, " ");

/** The listed items as a file's text. `items` is every item, to name the servers an agent uses. */
export function exportText(format: ExportFormat, listed: AccessItem[], items: AccessItem[]) {
  const rows = listed.map((item) => cellsOf(item, items));
  if (format === ExportFormat.csv) {
    return csvText([headings, ...rows]);
  }
  const line = (cells: string[]) => `| ${cells.join(" | ")} |\n`;
  return [
    line(headings),
    line(headings.map(() => "---")),
    ...rows.map((row) => line(row.map(markdownCell))),
  ].join("");
}

const types: Record<ExportFormat, string> = { csv: "text/csv", md: "text/markdown" };

/** Saves the listed items as a file on the person's computer. */
export function saveInventory(format: ExportFormat, text: string) {
  saveText(`inventory.${format}`, text, types[format]);
}
